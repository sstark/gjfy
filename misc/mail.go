package misc

import (
	"errors"
	"io"
	"log"
	"net/mail"
	"os/exec"
	"strings"
)

// CheckEmail returns an error unless addr is a plain email address. Such
// addresses are passed to the mail command, so anything that could be
// mistaken for an option is rejected too.
func CheckEmail(addr string) error {
	parsed, err := mail.ParseAddress(addr)
	if err != nil || parsed.Address != addr || strings.HasPrefix(addr, "-") {
		return errors.New("email must be a plain email address")
	}
	return nil
}

func NotifyMail(to, msg string) {
	go SendMail(to, "GJFY notice", msg)
}

func SendMail(to, subject, msg string) {
	sendmail := exec.Command("mail", "-s", subject, to)
	stdin, err := sendmail.StdinPipe()
	if err != nil {
		log.Println(err)
		return
	}
	stdout, err := sendmail.StdoutPipe()
	if err != nil {
		log.Println(err)
		return
	}
	sendmail.Start()
	stdin.Write([]byte(msg))
	stdin.Write([]byte("\n"))
	stdin.Close()
	io.ReadAll(stdout)
	sendmail.Wait()
	log.Printf("sending notification to %s done.\n", to)
}
