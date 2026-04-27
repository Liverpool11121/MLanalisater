package postgres

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func sqlString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func sqlNullableString(value *string) string {
	if value == nil {
		return "NULL"
	}
	return sqlString(*value)
}

func sqlNullableFloat64(value *float64) string {
	if value == nil {
		return "NULL"
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

func sqlNullableInt(value *int) string {
	if value == nil {
		return "NULL"
	}
	return strconv.Itoa(*value)
}

func sqlNullableBool(value *bool) string {
	if value == nil {
		return "NULL"
	}
	if *value {
		return "TRUE"
	}
	return "FALSE"
}

func sqlTime(value time.Time) string {
	return sqlString(value.UTC().Format(time.RFC3339Nano))
}

func sqlJSON(value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return sqlString(string(payload)) + "::jsonb", nil
}

func coalesceJSONTextQuery(innerSelect string) string {
	return fmt.Sprintf("SELECT COALESCE((%s), '')", innerSelect)
}

