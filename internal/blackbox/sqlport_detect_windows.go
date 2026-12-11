//go:build windows

package blackbox

import (
	"errors"
	"strings"

	winreg "golang.org/x/sys/windows/registry"
)

const (
	sqlServerRegRoot       = `SOFTWARE\Microsoft\Microsoft SQL Server`
	sqlInstanceNamesSubkey = sqlServerRegRoot + `\Instance Names\SQL`
)

type winSQLPortSource struct{}

// NewSQLPortSource returns the Windows registry-backed SQLPortSource.
func NewSQLPortSource() SQLPortSource {
	return winSQLPortSource{}
}

func (winSQLPortSource) Instances() ([]SQLInstance, error) {
	view := uint32(winreg.WOW64_64KEY)
	namesKey, err := winreg.OpenKey(winreg.LOCAL_MACHINE, sqlInstanceNamesSubkey, winreg.READ|view)
	if err != nil {
		if !errors.Is(err, winreg.ErrNotExist) {
			return nil, err
		}
		view = winreg.WOW64_32KEY
		namesKey, err = winreg.OpenKey(winreg.LOCAL_MACHINE, sqlInstanceNamesSubkey, winreg.READ|view)
		if err != nil {
			if errors.Is(err, winreg.ErrNotExist) {
				return nil, nil
			}
			return nil, err
		}
	}
	defer namesKey.Close()

	names, err := namesKey.ReadValueNames(0)
	if err != nil {
		return nil, err
	}

	access := winreg.READ | view
	var instances []SQLInstance
	for _, instName := range names {
		instID, _, err := namesKey.GetStringValue(instName)
		if err != nil {
			if errors.Is(err, winreg.ErrNotExist) {
				continue
			}
			return instances, err
		}
		if instID == "" || strings.ContainsAny(instID, `\/`) || strings.Contains(instID, "..") {
			continue
		}

		inst, ok, err := readSQLInstanceTCP(instName, instID, access)
		if err != nil {
			return instances, err
		}
		if ok {
			instances = append(instances, inst)
		}
	}
	return instances, nil
}

func readSQLInstanceTCP(instName, instID string, access uint32) (SQLInstance, bool, error) {
	tcpPath := sqlServerRegRoot + `\` + instID + `\MSSQLServer\SuperSocketNetLib\Tcp`
	tcpKey, err := winreg.OpenKey(winreg.LOCAL_MACHINE, tcpPath, access)
	if err != nil {
		if errors.Is(err, winreg.ErrNotExist) {
			return SQLInstance{}, false, nil
		}
		return SQLInstance{}, false, err
	}
	enabledVal, _, err := tcpKey.GetIntegerValue("Enabled")
	tcpKey.Close()
	if err != nil && !errors.Is(err, winreg.ErrNotExist) {
		return SQLInstance{}, false, err
	}
	tcpEnabled := err == nil && enabledVal != 0

	ipAllPath := tcpPath + `\IPAll`
	ipAllKey, err := winreg.OpenKey(winreg.LOCAL_MACHINE, ipAllPath, access)
	if err != nil {
		if errors.Is(err, winreg.ErrNotExist) {
			return SQLInstance{}, false, nil
		}
		return SQLInstance{}, false, err
	}
	defer ipAllKey.Close()

	staticPort, err := readOptionalRegString(ipAllKey, "TcpPort")
	if err != nil {
		return SQLInstance{}, false, err
	}
	dynamicPort, err := readOptionalRegString(ipAllKey, "TcpDynamicPorts")
	if err != nil {
		return SQLInstance{}, false, err
	}

	return SQLInstance{
		Name:        instName,
		StaticPort:  staticPort,
		DynamicPort: dynamicPort,
		TCPEnabled:  tcpEnabled,
	}, true, nil
}

func readOptionalRegString(k winreg.Key, name string) (string, error) {
	v, _, err := k.GetStringValue(name)
	if err != nil {
		if errors.Is(err, winreg.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	return v, nil
}
