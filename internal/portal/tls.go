package portal

import (
	"crypto/tls"
	"os"
	"sync"
	"time"
)

// ReloadingTLSConfig picks up atomically renewed certificate PEMs without a portal restart.
func ReloadingTLSConfig(certPath, keyPath string) *tls.Config {
	return reloadingTLSConfig(certPath, keyPath, time.Minute)
}

func reloadingTLSConfig(certPath, keyPath string, interval time.Duration) *tls.Config {
	var mu sync.Mutex
	var pair *tls.Certificate
	var checked time.Time
	return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		if pair != nil && time.Since(checked) < interval {
			return pair, nil
		}
		var current tls.Certificate
		var err error
		if certPath == keyPath {
			var data []byte
			data, err = os.ReadFile(certPath)
			if err == nil {
				current, err = tls.X509KeyPair(data, data)
			}
		} else {
			current, err = tls.LoadX509KeyPair(certPath, keyPath)
		}
		if err != nil {
			return nil, err
		}
		pair = &current
		checked = time.Now()
		return pair, nil
	}}
}
