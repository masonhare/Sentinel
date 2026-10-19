package discovery

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func localProfile(ctx context.Context) Fingerprint {
	f := Fingerprint{Engine: "native", LocalCategory: "Computer", Evidence: []string{"Local operating system: " + runtime.GOOS}}
	if runtime.GOOS == "windows" {
		task, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		script := `$c=Get-CimInstance Win32_ComputerSystem;$e=Get-CimInstance Win32_SystemEnclosure;[pscustomobject]@{Manufacturer=$c.Manufacturer;Model=$c.Model;Chassis=@($e.ChassisTypes)}|ConvertTo-Json -Compress`
		command := exec.CommandContext(task, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
		hideCommand(command)
		body, err := command.Output()
		if err == nil {
			var profile struct {
				Manufacturer string
				Model        string
				Chassis      []int
			}
			if json.Unmarshal(body, &profile) == nil {
				f.Manufacturer, f.Model = cleanEvidence(profile.Manufacturer), cleanEvidence(profile.Model)
				for _, kind := range profile.Chassis {
					if kind == 8 || kind == 9 || kind == 10 || kind == 14 || kind == 30 || kind == 31 || kind == 32 {
						f.LocalCategory = "Laptop"
					}
				}
			}
		}
	} else if runtime.GOOS == "linux" {
		manufacturer, _ := os.ReadFile("/sys/class/dmi/id/sys_vendor")
		model, _ := os.ReadFile("/sys/class/dmi/id/product_name")
		kind, _ := os.ReadFile("/sys/class/dmi/id/chassis_type")
		f.Manufacturer, f.Model = cleanEvidence(string(manufacturer)), cleanEvidence(string(model))
		chassis, _ := strconv.Atoi(strings.TrimSpace(string(kind)))
		if chassis == 8 || chassis == 9 || chassis == 10 || chassis == 14 || chassis == 30 || chassis == 31 || chassis == 32 {
			f.LocalCategory = "Laptop"
		}
	} else if runtime.GOOS == "darwin" {
		task, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		model, _ := exec.CommandContext(task, "sysctl", "-n", "hw.model").Output()
		f.Model = cleanEvidence(string(model))
		f.Manufacturer = "Apple"
		if strings.HasPrefix(f.Model, "MacBook") {
			f.LocalCategory = "Laptop"
		}
	}
	return f
}
