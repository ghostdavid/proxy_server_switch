package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

func parseIP(address string) net.IP {
	return net.ParseIP(address)
}

func joinSemicolon(entries []string) string {
	return strings.Join(entries, ";")
}

func NormalizeConfig(config Config) (Config, error) {
	address := strings.TrimSpace(config.ProxyAddress)
	if len(address) >= 2 && strings.HasPrefix(address, "[") && strings.HasSuffix(address, "]") {
		address = address[1 : len(address)-1]
	}
	ip := net.ParseIP(address)
	if ip == nil {
		return Config{}, errors.New("代理地址必须是有效的 IPv4 或 IPv6 地址。")
	}
	if config.ProxyPort < 1 || config.ProxyPort > 65535 {
		return Config{}, errors.New("端口号必须在 1 到 65535 之间。")
	}

	bypass := make([]string, 0, len(config.BypassAddresses))
	for _, entry := range config.BypassAddresses {
		value := strings.TrimSpace(entry)
		if value == "" || strings.EqualFold(value, "<local>") {
			continue
		}
		duplicate := false
		for _, existing := range bypass {
			if strings.EqualFold(existing, value) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			bypass = append(bypass, value)
		}
	}

	return Config{
		ProxyAddress: ip.String(), ProxyPort: config.ProxyPort,
		BypassAddresses: bypass, BypassLocal: config.BypassLocal, AutoStart: config.AutoStart,
	}, nil
}

func LoadConfig(path string) (Config, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("无法读取配置文件：%s\n%w", path, err)
	}
	defer file.Close()

	var raw map[string]json.RawMessage
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("无法读取配置文件：%s\n%w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("配置文件包含多个 JSON 值")
		}
		return Config{}, fmt.Errorf("无法读取配置文件：%s\n%w", path, err)
	}

	for _, name := range []string{"ProxyAddress", "ProxyPort", "BypassAddresses", "BypassLocal"} {
		if _, ok := raw[name]; !ok {
			return Config{}, fmt.Errorf("配置文件缺少字段：%s", name)
		}
	}

	var config Config
	if err := json.Unmarshal(raw["ProxyAddress"], &config.ProxyAddress); err != nil {
		return Config{}, fmt.Errorf("配置文件字段 ProxyAddress 必须是字符串：%w", err)
	}
	if err := json.Unmarshal(raw["ProxyPort"], &config.ProxyPort); err != nil {
		return Config{}, fmt.Errorf("配置文件字段 ProxyPort 必须是整数：%w", err)
	}
	if err := json.Unmarshal(raw["BypassAddresses"], &config.BypassAddresses); err != nil {
		return Config{}, fmt.Errorf("配置文件字段 BypassAddresses 必须是字符串数组：%w", err)
	}
	if string(raw["BypassLocal"]) == "null" {
		return Config{}, errors.New("配置文件字段 BypassLocal 必须是 true 或 false。")
	}
	if err := json.Unmarshal(raw["BypassLocal"], &config.BypassLocal); err != nil {
		return Config{}, fmt.Errorf("配置文件字段 BypassLocal 必须是 true 或 false：%w", err)
	}
	if value, ok := raw["AutoStart"]; ok {
		if string(value) == "null" {
			return Config{}, errors.New("配置文件字段 AutoStart 必须是 true 或 false。")
		}
		if err := json.Unmarshal(value, &config.AutoStart); err != nil {
			return Config{}, fmt.Errorf("配置文件字段 AutoStart 必须是 true 或 false：%w", err)
		}
	}
	if config.BypassAddresses == nil {
		config.BypassAddresses = []string{}
	}
	normalized, err := NormalizeConfig(config)
	if err != nil {
		return Config{}, fmt.Errorf("配置文件无效：%w", err)
	}
	return normalized, nil
}

func SaveConfig(config Config, path string) (Config, error) {
	normalized, err := NormalizeConfig(config)
	if err != nil {
		return Config{}, err
	}
	fullPath, err := filepath.Abs(path)
	if err != nil {
		return Config{}, fmt.Errorf("无法确定配置文件位置：%w", err)
	}
	directory := filepath.Dir(fullPath)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return Config{}, fmt.Errorf("无法创建配置目录：%s\n%w", directory, err)
	}
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return Config{}, fmt.Errorf("无法编码配置：%w", err)
	}
	data = append(data, '\n')

	temporary, err := os.CreateTemp(directory, ".proxy-switch-*.tmp")
	if err != nil {
		return Config{}, fmt.Errorf("无法创建临时配置文件：%w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	if _, err = temporary.Write(data); err == nil {
		err = temporary.Sync()
	}
	closeErr := temporary.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return Config{}, fmt.Errorf("无法写入配置文件：%s\n%w", fullPath, err)
	}
	if err := replaceFile(temporaryPath, fullPath); err != nil {
		return Config{}, fmt.Errorf("无法保存配置文件：%s\n%w", fullPath, err)
	}
	return normalized, nil
}
