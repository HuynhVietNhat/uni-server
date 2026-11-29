// Command release-sign creates the Agent release signing key and signs Agent
// binaries (spec 12.4). It belongs to the release pipeline: the Control Plane
// never holds the private key.
//
//	release-sign keygen --private FILE --public FILE
//	release-sign sign --key FILE BINARY...          writes BINARY.sig
//	release-sign verify --public FILE BINARY...     checks BINARY.sig
//	release-sign fingerprint --public FILE
package main

import (
	"crypto/ed25519"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/your-org/unified-server/agent/internal/release"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: release-sign keygen|sign|verify|fingerprint ...")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		err = keygen(os.Args[2:])
	case "sign":
		err = sign(os.Args[2:])
	case "verify":
		err = verify(os.Args[2:])
	case "fingerprint":
		err = fingerprint(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "release-sign:", err)
		os.Exit(1)
	}
}

func keygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	privPath := fs.String("private", "", "private key output (PEM)")
	pubPath := fs.String("public", "", "public key output (PEM)")
	_ = fs.Parse(args)
	if *privPath == "" || *pubPath == "" {
		return errors.New("--private and --public are required")
	}
	privPEM, pubPEM, err := release.GenerateKey()
	if err != nil {
		return err
	}
	// O_EXCL: never overwrite an existing signing key.
	f, err := os.OpenFile(*privPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(privPEM); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.WriteFile(*pubPath, pubPEM, 0o644); err != nil {
		return err
	}
	pub, _ := release.ParsePublicKey(pubPEM)
	fmt.Println("release key fingerprint (sha256):", release.Fingerprint(pub))
	return nil
}

func sign(args []string) error {
	fs := flag.NewFlagSet("sign", flag.ExitOnError)
	keyPath := fs.String("key", "", "private key (PEM)")
	_ = fs.Parse(args)
	raw, err := os.ReadFile(*keyPath)
	if err != nil {
		return err
	}
	priv, err := release.ParsePrivateKey(raw)
	if err != nil {
		return err
	}
	for _, path := range fs.Args() {
		binary, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path+".sig", release.Sign(priv, binary), 0o644); err != nil {
			return err
		}
		fmt.Println("signed", path)
	}
	return nil
}

func verify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	pubPath := fs.String("public", "", "public key (PEM)")
	_ = fs.Parse(args)
	pub, err := loadPublic(*pubPath)
	if err != nil {
		return err
	}
	for _, path := range fs.Args() {
		binary, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sig, err := os.ReadFile(path + ".sig")
		if err != nil {
			return err
		}
		if !release.Verify(pub, binary, sig) {
			return fmt.Errorf("%s: signature does not verify", path)
		}
		fmt.Println("verified", path)
	}
	return nil
}

func fingerprint(args []string) error {
	fs := flag.NewFlagSet("fingerprint", flag.ExitOnError)
	pubPath := fs.String("public", "", "public key (PEM)")
	_ = fs.Parse(args)
	pub, err := loadPublic(*pubPath)
	if err != nil {
		return err
	}
	fmt.Println(release.Fingerprint(pub))
	return nil
}

func loadPublic(path string) (ed25519.PublicKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return release.ParsePublicKey(raw)
}
