// Command account issues and resets Forklane credentials outside the HTTP API.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
	"server-greate/internal/bootstrap"
	d "server-greate/internal/domain/account"
	"server-greate/internal/service/auth"
	"server-greate/internal/store/postgres"
)

// main reports operator errors without printing secrets or database connection details.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run accepts only explicit issuance or reset and keeps passwords out of process arguments.
func run() error {
	var user d.User
	flag.StringVar(&user.Email, "email", "", "登录邮箱")
	flag.StringVar(&user.UserID, "owner", "", "迁移已有作品时的原始用户 ID")
	flag.StringVar(&user.Name, "name", "", "显示名称")
	reset := flag.Bool("reset", false, "重置密码并撤销旧浏览器会话")
	flag.Parse()
	if flag.NArg() != 0 || user.Email == "" || (*reset && (user.UserID != "" || user.Name != "")) {
		return errors.New("请指定 -email，发号时可指定 -owner 和 -name，重置时仅添加 -reset")
	}
	password, err := readPassword()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := bootstrap.Open(ctx)
	if err != nil {
		return errors.New("数据库连接或迁移失败，请检查 DATABASE_URL")
	}
	defer pool.Close()
	service := auth.New(postgres.NewAccounts(pool))
	if *reset {
		err = service.ResetPassword(ctx, user.Email, password)
	} else {
		err = service.Issue(ctx, user, password)
	}
	if err != nil {
		for _, expected := range []error{d.ErrInvalid, d.ErrPassword, d.ErrExists, d.ErrNotFound} {
			if errors.Is(err, expected) {
				return expected
			}
		}
		return errors.New("账号写入失败，请检查数据库")
	}
	if *reset {
		fmt.Println("密码已重置，旧浏览器会话已失效")
	} else {
		fmt.Println("账号已创建")
	}
	return nil
}

// readPassword prompts twice without echo or reads one bounded line from standard input.
func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(io.LimitReader(os.Stdin, 75)).ReadString('\n')
		if err != nil && err != io.EOF {
			return "", errors.New("无法读取密码")
		}
		return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), nil
	}
	fmt.Fprint(os.Stderr, "新密码（至少 8 个字符）: ")
	password, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", errors.New("无法读取密码")
	}
	fmt.Fprint(os.Stderr, "再次输入密码: ")
	confirm, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil || !bytes.Equal(password, confirm) {
		return "", errors.New("两次输入不同，未写入账号")
	}
	return string(password), nil
}
