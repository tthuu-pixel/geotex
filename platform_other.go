//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
)

func fatalBox(s string)                          { fmt.Println(s) }
func hideWindow(*exec.Cmd)                       {}
func focusWindow()                               {}
func fileDialog(kind, dir, name string) []string { return nil }
func shellOpen(p string) error                   { return nil }
func runWindow(url string)                       { fmt.Println(url); select {} }

func closeWindow() { os.Exit(0) }
