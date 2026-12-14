// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

package main

// Der Helfer unter Windows: Kindprozess ohne Konsolenfenster, sauberes
// Ende mit Strg+Pause, und „Mit Windows starten" über den Run-Schlüssel
// des Benutzers (helfer.go erklärt, warum es kein Tray-Symbol gibt).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	pAttachConsole         = kernel32.NewProc("AttachConsole")
	pFreeConsole           = kernel32.NewProc("FreeConsole")
	pSetConsoleCtrlHandler = kernel32.NewProc("SetConsoleCtrlHandler")
	// NtResumeProcess setzt alle Threads eines angehaltenen Prozesses fort.
	// exec.Cmd gibt den Thread-Handle von CreateProcess nicht heraus.
	pNtResumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")
)

const (
	autostartSchluessel = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartName       = "Bobcine"
)

type windowsHelferSystem struct {
	// konsoleMu: AttachConsole gilt für den ganzen Prozess — immer nur
	// ein Helfer zugleich.
	konsoleMu sync.Mutex
}

func helferSystemNeu() helferSystem { return &windowsHelferSystem{} }

// befehl: ohne Fenster (CREATE_NO_WINDOW gibt dem Helfer eine unsichtbare
// Konsole — die braucht Strg+Pause) und in einer eigenen Prozessgruppe,
// damit Strg+Pause nur ihn trifft.
func (s *windowsHelferSystem) befehl(ctx context.Context, exe string, args []string) *exec.Cmd {
	var cmd *exec.Cmd
	if ctx != nil {
		cmd = exec.CommandContext(ctx, exe, args...)
	} else {
		cmd = exec.Command(exe, args...)
	}
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	return cmd
}

// neuerJob: ein Job-Objekt je Helfer-Start. Darin liegen der Helfer und
// alles, was er startet (ffmpeg, ffprobe — Kinder erben den Job). Wird der
// letzte Handle geschlossen (Helfer zu Ende, oder Bobcine stürzt ab),
// beendet Windows alles darin (KILL_ON_JOB_CLOSE): kein verwaistes ffmpeg.
func neuerJob() (windows.Handle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

// inJobUndLos legt den angehaltenen Prozess pid in den Job und setzt ihn
// erst dann fort — so kann er vorher nichts starten, das ausserhalb läge.
func inJobUndLos(job windows.Handle, pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME,
		false, uint32(pid))
	if err != nil {
		return fmt.Errorf("OpenProcess: %w", err)
	}
	defer windows.CloseHandle(h)
	if job != 0 {
		if err := windows.AssignProcessToJobObject(job, h); err != nil {
			return fmt.Errorf("AssignProcessToJobObject: %w", err)
		}
	}
	if r, _, _ := pNtResumeProcess.Call(uintptr(h)); r != 0 {
		return fmt.Errorf("NtResumeProcess: 0x%x", r)
	}
	return nil
}

func (s *windowsHelferSystem) Starten(exe string, args []string, protokoll string) (helferProzess, error) {
	cmd := s.befehl(nil, exe, args)
	var aus io.WriteCloser
	if protokoll != "" {
		_ = os.MkdirAll(filepath.Dir(protokoll), 0o700)
		if st, err := os.Stat(protokoll); err == nil && st.Size() > 1<<20 {
			_ = os.Remove(protokoll)
		}
		if f, err := os.OpenFile(protokoll, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			aus = f
			cmd.Stdout, cmd.Stderr = f, f
		}
	}
	// Angehalten starten, in den Job legen, dann erst fortsetzen.
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	job, jobErr := neuerJob()
	if jobErr != nil {
		log.Printf("Helfer: kein Job-Objekt (%v) — er läuft trotzdem", jobErr)
	}
	schliessen := func() {
		if aus != nil {
			aus.Close()
		}
		if job != 0 {
			windows.CloseHandle(job)
		}
	}
	if err := cmd.Start(); err != nil {
		schliessen()
		return nil, err
	}
	if err := inJobUndLos(job, cmd.Process.Pid); err != nil {
		// Ohne Job lieber gar nicht als halb: hart weg, der Aufseher
		// versucht es später noch einmal.
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		schliessen()
		return nil, err
	}
	return &windowsHelferProzess{s: s, cmd: cmd, aus: aus, job: job, ende: make(chan struct{})}, nil
}

type windowsHelferProzess struct {
	s     *windowsHelferSystem
	cmd   *exec.Cmd
	aus   io.WriteCloser
	jobMu sync.Mutex     // Warten schliesst den Job, Anhalten beendet ihn
	job   windows.Handle // 0: ohne Job oder schon geschlossen
	ende  chan struct{}
	einst sync.Once
}

func (p *windowsHelferProzess) Warten() error {
	err := p.cmd.Wait()
	if p.aus != nil {
		p.aus.Close()
	}
	// Den Job schliessen beendet, was der Helfer an ffmpeg zurückliess.
	p.jobMu.Lock()
	if p.job != 0 {
		windows.CloseHandle(p.job)
		p.job = 0
	}
	p.jobMu.Unlock()
	p.einst.Do(func() { close(p.ende) })
	return err
}

// hartBeenden: alles im Job (Helfer samt ffmpeg), sonst nur den Helfer.
func (p *windowsHelferProzess) hartBeenden() {
	p.jobMu.Lock()
	defer p.jobMu.Unlock()
	if p.job != 0 && windows.TerminateJobObject(p.job, 1) == nil {
		return
	}
	_ = p.cmd.Process.Kill()
}

// Anhalten: Strg+Pause an die Prozessgruppe des Helfers (Go meldet das als
// os.Interrupt, der Helfer gibt seinen Auftrag zurück), höchstens frist
// warten, dann hart beenden.
func (p *windowsHelferProzess) Anhalten(frist time.Duration) {
	if err := p.s.strgPause(p.cmd.Process.Pid); err != nil {
		p.hartBeenden()
		return
	}
	select {
	case <-p.ende:
	case <-time.After(frist):
		p.hartBeenden()
	}
}

// strgPause: Die App hat keine eigene Konsole. Sie hängt sich kurz an die
// unsichtbare des Helfers, schickt Strg+Pause an dessen Prozessgruppe und
// löst sich wieder. Die App selbst gehört nicht zu dieser Gruppe; für den
// Fall der Fälle fängt sie os.Interrupt währenddessen ab, sonst beendete
// die Laufzeit von Go das Programm.
func (s *windowsHelferSystem) strgPause(pid int) error {
	s.konsoleMu.Lock()
	defer s.konsoleMu.Unlock()
	abfangen := make(chan os.Signal, 1)
	signal.Notify(abfangen, os.Interrupt)
	defer func() {
		go func() {
			time.Sleep(time.Second)
			signal.Stop(abfangen)
		}()
	}()
	if r, _, err := pAttachConsole.Call(uintptr(pid)); r == 0 {
		return fmt.Errorf("AttachConsole: %w", err)
	}
	defer pFreeConsole.Call()
	pSetConsoleCtrlHandler.Call(0, 1)
	defer pSetConsoleCtrlHandler.Call(0, 0)
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(pid))
}

// Ausfuehren: koppeln, abmelden — kurz, ohne Fenster, mit Ausgabe.
// Auch hier im eigenen Job: Beim Koppeln probiert der Helfer die Kodierer
// mit ffmpeg aus; läuft die Frist ab, geht alles zusammen weg.
func (s *windowsHelferSystem) Ausfuehren(ctx context.Context, exe string, args []string) (string, error) {
	cmd := s.befehl(ctx, exe, args)
	var aus bytes.Buffer
	cmd.Stdout, cmd.Stderr = &aus, &aus
	job, err := neuerJob()
	if err != nil {
		log.Printf("Helfer: kein Job-Objekt (%v)", err)
		job = 0
	} else {
		defer windows.CloseHandle(job)
		cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
		cmd.Cancel = func() error {
			if windows.TerminateJobObject(job, 1) == nil {
				return nil
			}
			return cmd.Process.Kill()
		}
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	if job != 0 {
		if err := inJobUndLos(job, cmd.Process.Pid); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return aus.String(), err
		}
	}
	err = cmd.Wait()
	return aus.String(), err
}

// autostartWert: so startet Windows die App bei der Anmeldung — minimiert.
func autostartWert() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return `"` + exe + `" --hintergrund`, nil
}

func (s *windowsHelferSystem) AutostartLesen() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartSchluessel, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(autostartName)
	if err != nil {
		return false
	}
	soll, err := autostartWert()
	return err == nil && strings.EqualFold(v, soll)
}

func (s *windowsHelferSystem) AutostartSetzen(an bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, autostartSchluessel, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !an {
		if err := k.DeleteValue(autostartName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	v, err := autostartWert()
	if err != nil {
		return err
	}
	return k.SetStringValue(autostartName, v)
}
