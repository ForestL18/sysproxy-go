package sysproxy

import (
	"net"
	"strings"
)

type ProxyConfig struct {
	Proxy struct {
		Enable     bool              `json:"enable"`
		SameForAll bool              `json:"same_for_all"`
		Servers    map[string]string `json:"servers"`
		Bypass     string            `json:"bypass"`
	} `json:"proxy"`
	PAC struct {
		Enable bool   `json:"enable"`
		URL    string `json:"url"`
	} `json:"pac"`
}

type serverAddr struct {
	host string
	port string
}

func Bool(v bool) *bool {
	return &v
}

func FormatServer(host, port string) string {
	host = cleanOutput(host)
	port = cleanOutput(port)

	if host == "" || port == "" || port == "0" {
		return ""
	}

	return net.JoinHostPort(host, port)
}

func cleanOutput(s string) string {
	s = strings.Trim(s, "'[]\" \n")
	return strings.TrimSpace(s)
}

func ParseServerString(server string) serverAddr {
	server = strings.TrimSpace(server)
	if server == "" {
		return serverAddr{}
	}
	if host, port, err := net.SplitHostPort(server); err == nil {
		return serverAddr{
			host: host,
			port: port,
		}
	}
	if strings.ContainsAny(server, "[]") || strings.Count(server, ":") != 1 {
		return serverAddr{}
	}
	lastIndex := strings.LastIndex(server, ":")
	return serverAddr{
		host: server[:lastIndex],
		port: server[lastIndex+1:],
	}
}
