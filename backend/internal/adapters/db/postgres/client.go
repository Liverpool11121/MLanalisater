package postgres

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	config Config
}

type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	SSLMode  string
}

func NewClient(dsn string) (*Client, error) {
	config, err := parseConfig(dsn)
	if err != nil {
		return nil, err
	}

	return &Client{config: config}, nil
}

func (c *Client) Ping(ctx context.Context) error {
	return c.withConn(ctx, func(conn *pgConn) error {
		_, err := conn.querySingleString(ctx, "SELECT 'ok'")
		return err
	})
}

func (c *Client) Exec(ctx context.Context, query string) error {
	return c.withConn(ctx, func(conn *pgConn) error {
		return conn.exec(ctx, query)
	})
}

func (c *Client) QuerySingleString(ctx context.Context, query string) (string, error) {
	var result string
	err := c.withConn(ctx, func(conn *pgConn) error {
		value, err := conn.querySingleString(ctx, query)
		if err != nil {
			return err
		}

		result = value
		return nil
	})

	return result, err
}

func (c *Client) withConn(ctx context.Context, fn func(conn *pgConn) error) error {
	conn, err := c.open(ctx)
	if err != nil {
		return err
	}
	defer conn.close()

	return fn(conn)
}

func (c *Client) open(ctx context.Context) (*pgConn, error) {
	address := net.JoinHostPort(c.config.Host, strconv.Itoa(c.config.Port))
	dialer := net.Dialer{Timeout: 5 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}

	conn := &pgConn{
		raw:    rawConn,
		reader: bufio.NewReader(rawConn),
		writer: bufio.NewWriter(rawConn),
		config: c.config,
	}

	if err := conn.startup(ctx); err != nil {
		rawConn.Close()
		return nil, err
	}

	return conn, nil
}

func parseConfig(dsn string) (Config, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return Config{}, err
	}

	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return Config{}, fmt.Errorf("unsupported postgres scheme: %s", parsed.Scheme)
	}

	password, _ := parsed.User.Password()
	host := parsed.Hostname()
	port := 5432
	if parsed.Port() != "" {
		parsedPort, err := strconv.Atoi(parsed.Port())
		if err != nil {
			return Config{}, err
		}
		port = parsedPort
	}

	sslMode := parsed.Query().Get("sslmode")
	if sslMode == "" {
		sslMode = "disable"
	}
	if sslMode != "disable" {
		return Config{}, fmt.Errorf("only sslmode=disable is supported by the built-in postgres client")
	}

	database := strings.TrimPrefix(parsed.Path, "/")
	if host == "" || database == "" || parsed.User.Username() == "" {
		return Config{}, errors.New("postgres dsn must include host, database, and user")
	}

	return Config{
		Host:     host,
		Port:     port,
		User:     parsed.User.Username(),
		Password: password,
		Database: database,
		SSLMode:  sslMode,
	}, nil
}

type pgConn struct {
	raw    net.Conn
	reader *bufio.Reader
	writer *bufio.Writer
	config Config
}

func (c *pgConn) close() {
	_ = c.raw.Close()
}

func (c *pgConn) startup(ctx context.Context) error {
	if err := c.writeStartupMessage(); err != nil {
		return err
	}

	var scramState *scramClient

	for {
		messageType, payload, err := c.readMessage()
		if err != nil {
			return err
		}

		switch messageType {
		case 'R':
			code := binary.BigEndian.Uint32(payload[:4])
			switch code {
			case 0:
				continue
			case 3:
				if err := c.writePasswordMessage(c.config.Password); err != nil {
					return err
				}
			case 5:
				if len(payload) < 8 {
					return errors.New("invalid md5 auth message")
				}
				if err := c.writePasswordMessage(md5Password(c.config.User, c.config.Password, payload[4:8])); err != nil {
					return err
				}
			case 10:
				state, err := newSCRAMClient(c.config.User, c.config.Password)
				if err != nil {
					return err
				}
				scramState = state
				if err := c.writeSASLInitialResponse(state); err != nil {
					return err
				}
			case 11:
				if scramState == nil {
					return errors.New("unexpected scram continue message")
				}
				response, err := scramState.continueAuth(string(payload[4:]))
				if err != nil {
					return err
				}
				if err := c.writeSASLResponse(response); err != nil {
					return err
				}
			case 12:
				if scramState == nil {
					return errors.New("unexpected scram final message")
				}
				if err := scramState.finish(string(payload[4:])); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unsupported authentication code %d", code)
			}
		case 'S', 'K', 'N':
			continue
		case 'Z':
			return nil
		case 'E':
			return parseErrorResponse(payload)
		default:
			return fmt.Errorf("unexpected startup message type %q", messageType)
		}
	}
}

func (c *pgConn) exec(_ context.Context, query string) error {
	if err := c.writeQuery(query); err != nil {
		return err
	}

	for {
		messageType, payload, err := c.readMessage()
		if err != nil {
			return err
		}

		switch messageType {
		case 'C', 'T', 'D', 'I', 'n', 'N':
			continue
		case 'Z':
			return nil
		case 'E':
			return parseErrorResponse(payload)
		default:
			return fmt.Errorf("unexpected exec message type %q", messageType)
		}
	}
}

func (c *pgConn) querySingleString(_ context.Context, query string) (string, error) {
	if err := c.writeQuery(query); err != nil {
		return "", err
	}

	var rowValue *string

	for {
		messageType, payload, err := c.readMessage()
		if err != nil {
			return "", err
		}

		switch messageType {
		case 'T', 'C', 'I', 'n', 'N':
			continue
		case 'D':
			value, err := parseSingleColumnDataRow(payload)
			if err != nil {
				return "", err
			}
			rowValue = &value
		case 'Z':
			if rowValue == nil {
				return "", nil
			}
			return *rowValue, nil
		case 'E':
			return "", parseErrorResponse(payload)
		default:
			return "", fmt.Errorf("unexpected query message type %q", messageType)
		}
	}
}

func (c *pgConn) writeStartupMessage() error {
	parameters := []string{
		"user", c.config.User,
		"database", c.config.Database,
		"client_encoding", "UTF8",
	}

	payload := make([]byte, 4)
	binary.BigEndian.PutUint32(payload, 196608)
	for _, value := range parameters {
		payload = append(payload, []byte(value)...)
		payload = append(payload, 0)
	}
	payload = append(payload, 0)

	length := int32(len(payload) + 4)
	packet := make([]byte, 4)
	binary.BigEndian.PutUint32(packet, uint32(length))
	packet = append(packet, payload...)

	if _, err := c.writer.Write(packet); err != nil {
		return err
	}

	return c.writer.Flush()
}

func (c *pgConn) writePasswordMessage(password string) error {
	return c.writeFramedMessage('p', append([]byte(password), 0))
}

func (c *pgConn) writeSASLInitialResponse(state *scramClient) error {
	initialResponse := state.firstMessage()
	payload := append([]byte("SCRAM-SHA-256"), 0)
	lengthBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(lengthBytes, uint32(len(initialResponse)))
	payload = append(payload, lengthBytes...)
	payload = append(payload, []byte(initialResponse)...)

	return c.writeFramedMessage('p', payload)
}

func (c *pgConn) writeSASLResponse(response string) error {
	return c.writeFramedMessage('p', []byte(response))
}

func (c *pgConn) writeQuery(query string) error {
	return c.writeFramedMessage('Q', append([]byte(query), 0))
}

func (c *pgConn) writeFramedMessage(messageType byte, payload []byte) error {
	frame := []byte{messageType}
	lengthBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(lengthBytes, uint32(len(payload)+4))
	frame = append(frame, lengthBytes...)
	frame = append(frame, payload...)

	if _, err := c.writer.Write(frame); err != nil {
		return err
	}

	return c.writer.Flush()
}

func (c *pgConn) readMessage() (byte, []byte, error) {
	messageType, err := c.reader.ReadByte()
	if err != nil {
		return 0, nil, err
	}

	lengthBytes := make([]byte, 4)
	if _, err := io.ReadFull(c.reader, lengthBytes); err != nil {
		return 0, nil, err
	}

	length := int(binary.BigEndian.Uint32(lengthBytes))
	payload := make([]byte, length-4)
	if _, err := io.ReadFull(c.reader, payload); err != nil {
		return 0, nil, err
	}

	return messageType, payload, nil
}

func parseSingleColumnDataRow(payload []byte) (string, error) {
	if len(payload) < 6 {
		return "", errors.New("invalid data row")
	}

	columnCount := int(binary.BigEndian.Uint16(payload[:2]))
	if columnCount < 1 {
		return "", nil
	}

	columnLength := int(int32(binary.BigEndian.Uint32(payload[2:6])))
	if columnLength < 0 {
		return "", nil
	}

	if len(payload) < 6+columnLength {
		return "", errors.New("invalid data row length")
	}

	return string(payload[6 : 6+columnLength]), nil
}

func parseErrorResponse(payload []byte) error {
	parts := map[byte]string{}
	for idx := 0; idx < len(payload) && payload[idx] != 0; {
		fieldType := payload[idx]
		idx++
		start := idx
		for idx < len(payload) && payload[idx] != 0 {
			idx++
		}
		if idx < len(payload) {
			parts[fieldType] = string(payload[start:idx])
			idx++
		}
	}

	if message, ok := parts['M']; ok {
		return errors.New(message)
	}

	return errors.New("postgres error")
}

func md5Password(user string, password string, salt []byte) string {
	first := md5.Sum([]byte(password + user))
	second := md5.Sum(append([]byte(hex.EncodeToString(first[:])), salt...))
	return "md5" + hex.EncodeToString(second[:])
}

type scramClient struct {
	user              string
	password          string
	clientNonce       string
	clientFirstBare   string
	serverFirst       string
	clientFinalNoProof string
	authMessage       string
	serverSignature   []byte
}

func newSCRAMClient(user string, password string) (*scramClient, error) {
	nonceBytes := make([]byte, 18)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}

	nonce := base64.StdEncoding.EncodeToString(nonceBytes)
	return &scramClient{
		user:        user,
		password:    password,
		clientNonce: nonce,
	}, nil
}

func (c *scramClient) firstMessage() string {
	c.clientFirstBare = fmt.Sprintf("n=%s,r=%s", escapeSCRAM(c.user), c.clientNonce)
	return "n,," + c.clientFirstBare
}

func (c *scramClient) continueAuth(serverFirst string) (string, error) {
	c.serverFirst = serverFirst
	attributes := parseSCRAMAttributes(serverFirst)
	nonce := attributes["r"]
	saltEncoded := attributes["s"]
	iterationsRaw := attributes["i"]

	if !strings.HasPrefix(nonce, c.clientNonce) {
		return "", errors.New("scram nonce mismatch")
	}

	salt, err := base64.StdEncoding.DecodeString(saltEncoded)
	if err != nil {
		return "", err
	}

	iterations, err := strconv.Atoi(iterationsRaw)
	if err != nil {
		return "", err
	}

	c.clientFinalNoProof = "c=biws,r=" + nonce
	c.authMessage = c.clientFirstBare + "," + c.serverFirst + "," + c.clientFinalNoProof

	saltedPassword := hi([]byte(c.password), salt, iterations)
	clientKey := hmacSHA256(saltedPassword, []byte("Client Key"))
	storedKey := sha256.Sum256(clientKey)
	clientSignature := hmacSHA256(storedKey[:], []byte(c.authMessage))
	clientProof := xorBytes(clientKey, clientSignature)

	serverKey := hmacSHA256(saltedPassword, []byte("Server Key"))
	c.serverSignature = hmacSHA256(serverKey, []byte(c.authMessage))

	return c.clientFinalNoProof + ",p=" + base64.StdEncoding.EncodeToString(clientProof), nil
}

func (c *scramClient) finish(serverFinal string) error {
	attributes := parseSCRAMAttributes(serverFinal)
	verifier, ok := attributes["v"]
	if !ok {
		if errorMessage, exists := attributes["e"]; exists {
			return errors.New(errorMessage)
		}
		return errors.New("scram final response missing verifier")
	}

	decoded, err := base64.StdEncoding.DecodeString(verifier)
	if err != nil {
		return err
	}

	if !hmac.Equal(decoded, c.serverSignature) {
		return errors.New("scram server signature mismatch")
	}

	return nil
}

func parseSCRAMAttributes(value string) map[string]string {
	result := map[string]string{}
	for _, part := range strings.Split(value, ",") {
		if len(part) >= 3 && part[1] == '=' {
			result[string(part[0])] = part[2:]
		}
	}
	return result
}

func escapeSCRAM(value string) string {
	value = strings.ReplaceAll(value, "=", "=3D")
	value = strings.ReplaceAll(value, ",", "=2C")
	return value
}

func hmacSHA256(key []byte, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func hi(password []byte, salt []byte, iterations int) []byte {
	mac := hmac.New(sha256.New, password)
	mac.Write(salt)
	mac.Write([]byte{0, 0, 0, 1})
	result := mac.Sum(nil)

	accumulated := make([]byte, len(result))
	copy(accumulated, result)

	for idx := 1; idx < iterations; idx++ {
		mac = hmac.New(sha256.New, password)
		mac.Write(result)
		result = mac.Sum(nil)
		for pos := range accumulated {
			accumulated[pos] ^= result[pos]
		}
	}

	return accumulated
}

func xorBytes(left []byte, right []byte) []byte {
	result := make([]byte, len(left))
	for idx := range left {
		result[idx] = left[idx] ^ right[idx]
	}
	return result
}
