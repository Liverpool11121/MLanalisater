import "./globals.css";

export const metadata = {
  title: "MLanalisator",
  description: "Сервис оценки недвижимости на локальной базе аналогов"
};

export default function RootLayout({
  children
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="ru">
      <body>{children}</body>
    </html>
  );
}
