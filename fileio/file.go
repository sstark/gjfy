package fileio

import (
	"log"
	"os"
	"path"
)

var (
	myName    = "gjfy"
	configDir = "/etc/" + myName
)

// fileOrFunc works like tryReadFile, except it will run a callback
// function and return its result instead of an empty byte slice.
// if the file is not accessible.
// The callback must take a string argument (the filename).
func FileOrFunc(fn string, def func(string) []byte) []byte {
	pn := TryReadFile(fn)
	if len(pn) > 0 {
		return pn
	}
	return def(fn)
}

// fileOrConst works like tryReadFile, except it returns a string
// and, if the file is not accessible, a default string.
func FileOrConst(fn string, def string) string {
	pn := TryReadFile(fn)
	if len(pn) > 0 {
		return string(pn)
	}
	return def
}

// tryReadFile takes a _filename_ and uses tryFile() to find the file and
// eventually return its contents. If the files was not found or is unreadable
// returns an empty byte slice.
func TryReadFile(fn string) []byte {
	pn := TryFile(fn)
	contents, err := os.ReadFile(pn)
	if err == nil {
		return contents
	}
	return []byte{}
}

// tryFile takes a _filename_ as an argument and tries several directories to
// find this file. In the case of success it returns the full path name,
// otherwise it returns the empty string.
func TryFile(fn string) string {
	pn := LocateFile(fn)
	if pn == "" {
		log.Println("could not find", fn)
	} else {
		log.Printf("found %s in %s\n", fn, path.Dir(pn))
	}
	return pn
}

// LocateFile works like TryFile, but does not log. The working directory
// takes precedence over the config directory.
func LocateFile(fn string) string {
	var dirs []string
	if cwd, err := os.Getwd(); err == nil {
		dirs = append(dirs, cwd)
	}
	dirs = append(dirs, configDir)
	for _, dir := range dirs {
		pn := path.Join(dir, fn)
		if f, err := os.Open(pn); err == nil {
			f.Close()
			return pn
		}
	}
	return ""
}
