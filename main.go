package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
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
	"path/filepath"
	"runtime"
	"sort"
	"syscall"
	"time"
)

//go:embed web art/lite art/atlas-mobile
var embedded embed.FS

const homeAddr = "0.0.0.0:3000"
const appVersion = "4.4.0"
const appDisplayName = "SALTWARS"

func main() {
	if hardwareAuxiliaryMode() {
		return
	}
	address := flag.String("addr", homeAddr, "IP:порт (по умолчанию весь локальный IPv4, 3000/8080)")
	autoOpen := flag.Bool("open", runtime.GOOS == "windows", "открыть стартовую страницу на компьютере ведущего")
	showVersion := flag.Bool("version", false, "показать версию и выйти без запуска сервера")
	showHardware := flag.Bool("hardware-report", false, "добровольно сохранить характеристики ПК в локальный JSON и выйти")
	showEncyclopedia := flag.Bool("encyclopedia-json", false, "вывести данные энциклопедии в JSON и выйти без запуска сервера")
	flag.Parse()
	if *showHardware {
		if err := hardwareReportMain(); err != nil {
			fmt.Fprintln(os.Stderr, "Не удалось сохранить отчёт. Распакуйте игру в свою папку с правом записи и повторите запуск.")
			os.Exit(1)
		}
		return
	}
	if *showEncyclopedia {
		if err := json.NewEncoder(os.Stdout).Encode(encyclopediaData()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *showVersion {
		fmt.Println("SALTWARS " + appVersion)
		return
	}
	ln, fallback, err := listenContour(*address, net.Listen)
	if fallback {
		fmt.Println("Порт 3000 не удалось открыть. Пробуем 8080…")
	}
	if err != nil {
		fatalStart("Не удалось запустить сервер: %v\nУкажите свободный порт, например: SALTWARS.exe -addr 0.0.0.0:8090", err)
	}
	defer ln.Close()
	content, err := fs.Sub(embedded, "web")
	if err != nil {
		fatalStart("Не удалось открыть встроенные файлы игры: %v", err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	lan := localAddresses()
	bind, _ := ln.Addr().(*net.TCPAddr)
	local := bind.IP.String()
	if bind.IP.IsUnspecified() {
		local = "127.0.0.1"
		if bind.IP.To4() == nil {
			local = "::1"
		}
	}
	allowed := map[string]bool{}
	if bind.IP.IsUnspecified() {
		allowed["127.0.0.1"] = true
		allowed["::1"] = true
		for _, ip := range lan {
			allowed[ip] = true
		}
	} else {
		allowed[bind.IP.String()] = true
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	game := newHub()
	if home, e := os.UserConfigDir(); e == nil {
		dir := filepath.Join(home, "SALTWARS", "reports")
		game.store = newReportStore(dir, reportEndpoint())
		if game.store != nil {
			fmt.Println(appDisplayName+": отчёты", dir)
			defer func() { close(game.store.queue); game.store.done.Wait() }()
		}
	}
	game.replay = newReplayStore(standardReplayLimits)
	go game.run(ctx.Done())
	web := newWeb(game, content, allowed, embedded)
	web.discovery = newLANDiscovery(game, allowed, bind.Port)
	defer web.discovery.close()
	server := &http.Server{
		Handler:           web,
		ReadTimeout:       8 * time.Second,
		ReadHeaderTimeout: 4 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    8192,
		ErrorLog:          log.New(os.Stderr, "Сервер: ", 0),
	}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		stop()
		game.close()
		deadline, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := server.Shutdown(deadline); err != nil {
			_ = server.Close()
		}
	}()
	url := "http://" + net.JoinHostPort(local, port)
	fmt.Println(appDisplayName + " " + appVersion + " • локальная стратегия")
	fmt.Printf("На этом компьютере: %s\n", url)
	var found bool
	if !bind.IP.IsUnspecified() && !bind.IP.IsLoopback() {
		fmt.Printf("Для других игроков: %s\n", url)
		found = true
	} else if bind.IP.IsUnspecified() {
		for _, ip := range lan {
			if inviteIPv4(ip) {
				fmt.Printf("Для других игроков: http://%s\n", net.JoinHostPort(ip, port))
				found = true
			}
		}
	}
	if !found {
		fmt.Println("Нет опубликованного IPv4-адреса локальной сети. Игра доступна на этом компьютере.")
	}
	if found {
		fmt.Println("Друзьям отправьте адрес «Для других игроков» из вашей общей сети, не 127.0.0.1.")
	}
	fmt.Println("Комнату создаёт один игрок. Остальные выбирают её через «Играть» в локальной сети или открывают ссылку приглашения.")
	fmt.Println("Не закрывайте это окно во время матча. Чтобы выключить сервер, нажмите Ctrl+C.")
	if *autoOpen {
		go func() {
			if err := openBrowser(url); err != nil {
				fmt.Printf("Не удалось открыть браузер автоматически. Откройте вручную: %s\n", url)
			}
		}()
	}
	if err := server.Serve(ln); errors.Is(err, http.ErrServerClosed) {
		<-shutdownDone
		fmt.Println("Сервер остановлен.")
	} else if err != nil {
		fatalStart("Ошибка локального сервера: %v", err)
	}
}

func listenContour(address string, listen func(network, address string) (net.Listener, error)) (net.Listener, bool, error) {
	network := "tcp"
	if host, _, _ := net.SplitHostPort(address); net.ParseIP(host).To4() != nil {
		network = "tcp4"
	}
	ln, err := listen(network, address)
	if err == nil || address != homeAddr {
		return ln, false, err
	}
	ln, err = listen("tcp4", "0.0.0.0:8080")
	return ln, true, err
}

func fatalStart(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
	if runtime.GOOS == "windows" && len(os.Args) == 1 {
		fmt.Fprintln(os.Stderr, "Нажмите Enter, чтобы закрыть это окно.")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(1)
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		root := os.Getenv("SystemRoot")
		if root == "" {
			return errors.New("SystemRoot не задан")
		}
		cmd = exec.Command(filepath.Join(root, "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Run()
}

func localAddresses() []string {
	ifaces, _ := net.Interfaces()
	set := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ip, _, _ := net.ParseCIDR(addr.String())
			if ip != nil && (ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast()) {
				set[ip.String()] = true
			}
		}
	}
	ips := make([]string, 0, len(set))
	for ip := range set {
		ips = append(ips, ip)
	}
	sortLAN(ips)
	return ips
}

// Do not make an APIPA fallback the default when a regular private LAN
// address is also available. Keep all candidates for multi-adapter hosts.
func sortLAN(ips []string) {
	sort.Slice(ips, func(i, j int) bool {
		a, b := net.ParseIP(ips[i]).IsLinkLocalUnicast(), net.ParseIP(ips[j]).IsLinkLocalUnicast()
		if a != b {
			return !a
		}
		return ips[i] < ips[j]
	})
}

func inviteIPv4(addr string) bool {
	ip := net.ParseIP(addr)
	return ip != nil && ip.To4() != nil && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}
