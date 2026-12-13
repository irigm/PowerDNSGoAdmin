package handlers

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// placeholderHTML отдаётся, пока фронтенд не собран.
const placeholderHTML = `<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>PowerDNS Admin</title>
<style>
body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;max-width:44rem;margin:12vh auto;padding:0 1.5rem;line-height:1.6;color:#111}
code{background:#f3f4f6;padding:.15rem .4rem;border-radius:.25rem}
@media (prefers-color-scheme:dark){body{background:#0b1220;color:#e5e7eb}code{background:#1f2937}}
</style>
</head>
<body>
<h1>PowerDNS Admin</h1>
<p>Фронтенд ещё не собран. Выполните:</p>
<pre><code>cd frontend
npm ci
npm run build
</code></pre>
<p>и пересоберите бинарник командой <code>go build</code> — SPA встраивается через <code>go:embed</code>.</p>
</body>
</html>
`

// SPAHandler раздаёт статику собранного фронтенда и делает fallback на
// index.html для клиентских маршрутов.
func SPAHandler(assets fs.FS) http.Handler {
	if assets == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			serveIndex(w, []byte(placeholderHTML))
		})
	}

	fileServer := http.FileServer(http.FS(assets))
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil || len(index) == 0 {
		index = []byte(placeholderHTML)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeErr(w, http.StatusMethodNotAllowed, "метод не поддерживается", nil)
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != "." && !strings.Contains(name, "..") {
			if f, err := assets.Open(name); err == nil {
				info, statErr := f.Stat()
				_ = f.Close()
				if statErr == nil && !info.IsDir() {
					if strings.HasPrefix(name, "assets/") {
						w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					}
					fileServer.ServeHTTP(w, r)
					return
				}
			}
			// Отсутствующие статические файлы не должны подменяться index.html:
			// иначе браузер получает HTML под видом картинки или скрипта.
			// Пути клиентских маршрутов (в т.ч. id зон вида example.org.)
			// сюда не попадают — они не начинаются с assets/ и не в списке ниже.
			if strings.HasPrefix(name, "assets/") || isStaticAsset(name) {
				writeErr(w, http.StatusNotFound, "файл не найден", nil)
				return
			}
		}

		serveIndex(w, index)
	})
}

// isStaticAsset перечисляет файлы в корне сборки, которые не являются SPA-маршрутами.
func isStaticAsset(name string) bool {
	switch name {
	case "favicon.ico", "favicon.svg", "robots.txt", "manifest.webmanifest",
		"apple-touch-icon.png", "site.webmanifest":
		return true
	default:
		return false
	}
}

func serveIndex(w http.ResponseWriter, index []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(index)
}
