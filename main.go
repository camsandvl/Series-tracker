package main

import (
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

var db *sql.DB

func main() {
	var err error

	db, err = sql.Open("sqlite", "file:series.db")
	if err != nil {
		fmt.Println("Error abriendo la base de datos:", err)
		return
	}
	defer db.Close()

	db.Exec(`CREATE TABLE IF NOT EXISTS series (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		current_episode INTEGER NOT NULL,
		total_episodes INTEGER NOT NULL
	)`)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	fmt.Println("Servidor en http://localhost:8080")

	for {
		conn, err := listener.Accept()
		if err != nil {
			continue
		}
		go handleConnection(conn)
	}
}

func handleConnection(conn net.Conn) {
	defer conn.Close()

	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return
	}
	raw := string(buf[:n])

	firstLine := strings.Split(raw, "\r\n")[0]
	parts := strings.Split(firstLine, " ")
	if len(parts) < 2 {
		return
	}
	method := parts[0]
	fullPath := parts[1]

	path := fullPath
	queryString := ""
	if i := strings.Index(fullPath, "?"); i != -1 {
		path = fullPath[:i]
		queryString = fullPath[i+1:]
	}

	contentLength := 0
	for _, line := range strings.Split(raw, "\r\n") {
		if strings.HasPrefix(line, "Content-Length:") {
			contentLength, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Content-Length:")))
		}
	}
	body := ""
	if i := strings.Index(raw, "\r\n\r\n"); i != -1 {
		body = raw[i+4:]
		if len(body) > contentLength {
			body = body[:contentLength]
		}
	}

	switch {
	case method == "GET" && path == "/":
		handleIndex(conn)
	case method == "GET" && path == "/create":
		handleCreateForm(conn)
	case method == "POST" && path == "/create":
		handleCreatePost(conn, body)
	case method == "POST" && path == "/update":
		handleUpdate(conn, queryString)
	case method == "DELETE" && path == "/delete":
		handleDelete(conn, queryString)
	case method == "GET" && path == "/favicon.ico":
		handleFavicon(conn)
	default:
		respond(conn, "404 Not Found", "text/plain", "404 Not Found")
	}
}

func handleIndex(conn net.Conn) {
	rows, err := db.Query("SELECT id, name, current_episode, total_episodes FROM series")
	if err != nil {
		respond(conn, "500 Internal Server Error", "text/plain", "Error DB")
		return
	}
	defer rows.Close()

	tableRows := ""
	for rows.Next() {
		var id, current, total int
		var name string
		rows.Scan(&id, &name, &current, &total)

		progress := 0
		if total > 0 {
			progress = current * 100 / total
		}

		completeText := ""
		if current >= total {
			completeText = " ✅ Completa"
		}

		tableRows += fmt.Sprintf(`
		<tr>
			<td>%s%s</td>
			<td>%d</td>
			<td>%d</td>
			<td>
				<div class="progress-bar-bg">
					<div class="progress-bar-fill" style="width:%d%%"></div>
				</div>
				<small>%d%%</small>
			</td>
			<td>
				<button onclick="cambiarEp(%d, -1)">-1</button>
				<button onclick="cambiarEp(%d, 1)">+1</button>
				<button onclick="eliminar(%d)" class="btn-delete">Eliminar</button>
			</td>
		</tr>`, name, completeText, current, total, progress, progress, id, id, id)
	}

	html := `<!DOCTYPE html>
<html lang="es">
<head>
	<meta charset="UTF-8">
	<meta name="viewport" content="width=device-width, initial-scale=1">
	<title>Series Tracker</title>
	<link rel="icon" href="/favicon.ico">
	<style>
		body { font-family: Arial, sans-serif; max-width: 900px; margin: 0 auto; padding: 20px; background: #f0f0f0; }
		h1 { text-align: center; }
		a.btn { display: inline-block; margin-bottom: 16px; padding: 8px 16px; background: #333; color: white; text-decoration: none; border-radius: 4px; }
		table { width: 100%; border-collapse: collapse; background: white; border-radius: 8px; overflow: hidden; }
		th, td { padding: 12px; text-align: left; border-bottom: 1px solid #ddd; }
		th { background: #333; color: white; }
		tr:hover { background: #f9f9f9; }
		button { padding: 6px 10px; margin: 2px; border: none; border-radius: 4px; cursor: pointer; background: #555; color: white; }
		button:hover { background: #333; }
		.btn-delete { background: #c0392b; }
		.btn-delete:hover { background: #922b21; }
		.progress-bar-bg { background: #ddd; border-radius: 4px; height: 10px; width: 100px; }
		.progress-bar-fill { background: #27ae60; height: 10px; border-radius: 4px; }
		@media (max-width: 600px) {
			table, thead, tbody, th, td, tr { display: block; }
			th { display: none; }
			td { border: none; padding: 4px 12px; }
			tr { border: 1px solid #ddd; margin-bottom: 10px; background: white; border-radius: 8px; }
		}
	</style>
</head>
<body>
	<h1>Series Tracker</h1>
	<a class="btn" href="/create">+ Agregar serie</a>
	<table>
		<thead>
			<tr>
				<th>Nombre</th>
				<th>Episodio actual</th>
				<th>Total</th>
				<th>Progreso</th>
				<th>Acciones</th>
			</tr>
		</thead>
		<tbody>` + tableRows + `</tbody>
	</table>

	<script>
		async function cambiarEp(id, delta) {
			await fetch('/update?id=' + id + '&delta=' + delta, { method: 'POST' });
			location.reload();
		}

		async function eliminar(id) {
			if (!confirm('Eliminar esta serie?')) return;
			await fetch('/delete?id=' + id, { method: 'DELETE' });
			location.reload();
		}
	</script>
</body>
</html>`

	respond(conn, "200 OK", "text/html; charset=utf-8", html)
}

func handleCreateForm(conn net.Conn) {
	html := `<!DOCTYPE html>
<html lang="es">
<head>
	<meta charset="UTF-8">
	<title>Agregar serie</title>
	<link rel="icon" href="/favicon.ico">
	<style>
		body { font-family: Arial, sans-serif; max-width: 500px; margin: 40px auto; padding: 20px; background: #f0f0f0; }
		h2 { margin-bottom: 20px; }
		form { background: white; padding: 24px; border-radius: 8px; }
		label { display: block; margin-bottom: 14px; font-weight: bold; }
		input { display: block; width: 100%; padding: 8px; margin-top: 4px; border: 1px solid #ccc; border-radius: 4px; box-sizing: border-box; }
		button { margin-top: 16px; padding: 10px 20px; background: #333; color: white; border: none; border-radius: 4px; cursor: pointer; }
		button:hover { background: #111; }
		a { display: inline-block; margin-top: 10px; color: #555; }
	</style>
</head>
<body>
	<h2>Agregar nueva serie</h2>
	<form method="POST" action="/create">
		<label>Nombre
			<input type="text" name="series_name" required>
		</label>
		<label>Episodio actual
			<input type="number" name="current_episode" min="1" value="1" required>
		</label>
		<label>Total de episodios
			<input type="number" name="total_episodes" min="1" required>
		</label>
		<button type="submit">Agregar</button>
	</form>
	<a href="/">← Volver</a>
</body>
</html>`

	respond(conn, "200 OK", "text/html; charset=utf-8", html)
}

func handleCreatePost(conn net.Conn, body string) {
	fields := parseForm(body)
	name := strings.TrimSpace(fields["series_name"])
	currentStr := fields["current_episode"]
	totalStr := fields["total_episodes"]

	errMsg := ""
	current, err1 := strconv.Atoi(currentStr)
	total, err2 := strconv.Atoi(totalStr)

	if name == "" {
		errMsg = "El nombre no puede estar vacío."
	} else if err1 != nil || current < 1 {
		errMsg = "El episodio actual debe ser un número mayor a 0."
	} else if err2 != nil || total < 1 {
		errMsg = "El total de episodios debe ser un número mayor a 0."
	} else if current > total {
		errMsg = "El episodio actual no puede ser mayor al total."
	}

	if errMsg != "" {
		html := `<!DOCTYPE html><html lang="es"><head><meta charset="UTF-8"><title>Error</title>
		<style>
			body{font-family:Arial;max-width:500px;margin:40px auto;padding:20px;background:#f0f0f0}
			.error{color:red;margin-bottom:12px}
			form{background:white;padding:24px;border-radius:8px}
			label{display:block;margin-bottom:14px;font-weight:bold}
			input{display:block;width:100%;padding:8px;margin-top:4px;border:1px solid #ccc;border-radius:4px;box-sizing:border-box}
			button{margin-top:16px;padding:10px 20px;background:#333;color:white;border:none;border-radius:4px;cursor:pointer}
			a{display:inline-block;margin-top:10px;color:#555}
		</style></head>
		<body><h2>Agregar nueva serie</h2>
		<p class="error">` + errMsg + `</p>
		<form method="POST" action="/create">
			<label>Nombre<input type="text" name="series_name" value="` + name + `" required></label>
			<label>Episodio actual<input type="number" name="current_episode" value="` + currentStr + `" min="1" required></label>
			<label>Total de episodios<input type="number" name="total_episodes" value="` + totalStr + `" min="1" required></label>
			<button type="submit">Agregar</button>
		</form>
		<a href="/">← Volver</a></body></html>`
		respond(conn, "400 Bad Request", "text/html; charset=utf-8", html)
		return
	}

	db.Exec("INSERT INTO series (name, current_episode, total_episodes) VALUES (?, ?, ?)", name, current, total)
	redirect(conn, "/")
}

func handleUpdate(conn net.Conn, queryString string) {
	params := parseForm(queryString)
	id := params["id"]
	delta := params["delta"]

	if delta == "-1" {
		db.Exec("UPDATE series SET current_episode = current_episode - 1 WHERE id = ? AND current_episode > 1", id)
	} else {
		db.Exec("UPDATE series SET current_episode = current_episode + 1 WHERE id = ? AND current_episode < total_episodes", id)
	}

	respond(conn, "200 OK", "text/plain", "ok")
}

func handleDelete(conn net.Conn, queryString string) {
	params := parseForm(queryString)
	id := params["id"]
	db.Exec("DELETE FROM series WHERE id = ?", id)
	respond(conn, "200 OK", "text/plain", "ok")
}

func handleFavicon(conn net.Conn) {
	ico := []byte{
		0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x01, 0x01,
		0x00, 0x00, 0x01, 0x00, 0x18, 0x00, 0x30, 0x00,
		0x00, 0x00, 0x16, 0x00, 0x00, 0x00, 0x28, 0x00,
		0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x02, 0x00,
		0x00, 0x00, 0x01, 0x00, 0x18, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x27, 0xae,
		0x60, 0x00, 0x00, 0x00, 0x00, 0x00,
	}
	header := "HTTP/1.1 200 OK\r\nContent-Type: image/x-icon\r\nContent-Length: " +
		strconv.Itoa(len(ico)) + "\r\n\r\n"
	conn.Write(append([]byte(header), ico...))
}

func respond(conn net.Conn, status, contentType, body string) {
	resp := "HTTP/1.1 " + status + "\r\n" +
		"Content-Type: " + contentType + "\r\n" +
		"Content-Length: " + strconv.Itoa(len(body)) + "\r\n" +
		"\r\n" + body
	conn.Write([]byte(resp))
}

func redirect(conn net.Conn, location string) {
	resp := "HTTP/1.1 303 See Other\r\n" +
		"Location: " + location + "\r\n" +
		"Content-Length: 0\r\n\r\n"
	conn.Write([]byte(resp))
}

func parseForm(s string) map[string]string {
	result := map[string]string{}
	for _, pair := range strings.Split(s, "&") {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) == 2 {
			result[kv[0]] = urlDecode(kv[1])
		}
	}
	return result
}

func urlDecode(s string) string {
	s = strings.ReplaceAll(s, "+", " ")
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			v, err := strconv.ParseInt(s[i+1:i+3], 16, 32)
			if err == nil {
				out.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}
