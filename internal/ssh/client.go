package ssh

import (
	"fmt"
	"net"
	"os"
	"time"

	"ssh-proxy/internal/models"

	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// NewClient creates an SSH client for the given server config.
func NewClient(server *models.Server) (*gossh.Client, error) {
	authMethods, err := buildAuthMethods(server)
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}

	config := &gossh.ClientConfig{
		User:            server.User,
		Auth:            authMethods,
		HostKeyCallback: gossh.InsecureIgnoreHostKey(),
		Timeout:         15 * time.Second,
	}

	if server.Port == 0 {
		server.Port = 22
	}
	addr := fmt.Sprintf("%s:%d", server.Host, server.Port)

	client, err := gossh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}

	return client, nil
}

func buildAuthMethods(server *models.Server) ([]gossh.AuthMethod, error) {
	var methods []gossh.AuthMethod

	switch server.AuthMethod {
	case "password":
		methods = append(methods, gossh.Password(server.Password))

	case "key":
		method, err := publicKeyAuth(server)
		if err != nil {
			return nil, err
		}
		methods = append(methods, method)

	case "agent":
		method, err := sshAgentAuth()
		if err != nil {
			return nil, err
		}
		methods = append(methods, method)

	default:
		return nil, fmt.Errorf("unknown auth method: %s", server.AuthMethod)
	}

	return methods, nil
}

func publicKeyAuth(server *models.Server) (gossh.AuthMethod, error) {
	var keyBytes []byte

	if server.KeyContent != "" {
		keyBytes = []byte(server.KeyContent)
	} else if server.KeyPath != "" {
		var err error
		keyBytes, err = os.ReadFile(server.KeyPath)
		if err != nil {
			return nil, fmt.Errorf("read key file %s: %w", server.KeyPath, err)
		}
	} else {
		return nil, fmt.Errorf("key auth requires keyPath or keyContent")
	}

	var signer gossh.Signer
	var err error

	if server.Passphrase != "" {
		signer, err = gossh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(server.Passphrase))
	} else {
		signer, err = gossh.ParsePrivateKey(keyBytes)
	}
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	return gossh.PublicKeys(signer), nil
}

func sshAgentAuth() (gossh.AuthMethod, error) {
	socket := os.Getenv("SSH_AUTH_SOCK")
	if socket == "" {
		return nil, fmt.Errorf("SSH_AUTH_SOCK not set")
	}

	conn, err := net.Dial("unix", socket)
	if err != nil {
		return nil, fmt.Errorf("connect to ssh-agent: %w", err)
	}

	agentClient := agent.NewClient(conn)
	signers, err := agentClient.Signers()
	if err != nil {
		return nil, fmt.Errorf("get signers from agent: %w", err)
	}

	return gossh.PublicKeys(signers...), nil
}
