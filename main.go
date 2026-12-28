// Command knopka serves a self-contained quiz on a trusted local network.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"quizlan/internal/demo"
	"quizlan/internal/server"
)

//go:embed web/dist
var assets embed.FS

func main() {
	port := flag.Int("port", 7890, "Порт HTTP, 0 для автоматического выбора")
	openBrowser := flag.Bool("open", true, "Открывать браузер при запуске")
	local := flag.Bool("local", false, "Принимать подключения только с этого компьютера")
	flag.Parse()
	site, err := fs.Sub(assets, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := fs.Stat(site, "index.html"); err != nil {
		log.Fatal("Сначала соберите интерфейс командой npm run build")
	}
	host := ""
	if *local {
		host = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(*port)))
	if err != nil && errors.Is(err, syscall.EADDRINUSE) {
		ln, err = net.Listen("tcp", net.JoinHostPort(host, "0"))
	}
	if err != nil {
		log.Fatal(err)
	}
	url := fmt.Sprintf("http://localhost:%d", ln.Addr().(*net.TCPAddr).Port)
	app := server.New(site, demo.Package())
	defer app.Close()
	srv := &http.Server{Handler: app, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	fmt.Printf("\n  КНОПКА  •  Локальная викторина\n\n  Откройте %s\n  Пригласите друзей по QR-коду в комнате.\n  Оставьте это окно открытым до конца игры. Для остановки нажмите Ctrl+C.\n\n", url)
	if *openBrowser {
		go launch(url)
	}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Print(err)
	}
}

func launch(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Run(); err != nil {
		log.Printf("Откройте вручную %s", url)
	}
}
