package bundle

import (
	"bytes"
	"crypto/sha256"
	"debug/macho"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

// A signature is a "super blob" at the end of the program holding, for one
// with no certificate, a code directory, an empty list of requirements and an
// empty certificate. The code directory has a hash of every page of the
// program, and of the bundle's property list and list of files, and its own
// hash is what identifies the app. The layouts are in Apple's sources:
// https://github.com/apple-oss-distributions/xnu/blob/main/osfmk/kern/cs_blobs.h
const (
	loadSegment64    = 0x19
	loadSignature    = 0x1D
	loadMinVersion   = 0x24 // from before loadBuildVersion
	loadBuildVersion = 0x32

	magicSuperBlob     = 0xFADE0CC0
	magicDirectory     = 0xFADE0C02
	magicRequirements  = 0xFADE0C01
	magicCertificate   = 0xFADE0B01
	slotRequirements   = 2
	slotCertificate    = 0x10000
	directoryVersion   = 0x20500
	directorySize      = 96
	flagAdHoc          = 0x2
	flagRuntime        = 0x10000
	hashSHA256         = 2
	mainBinary         = 1
	specialHashes      = 3
	linkeditAlign      = 0x4000
	signatureAlign     = 16
	superBlobIndexSize = 12 + 3*8
)

var (
	le = binary.LittleEndian
	be = binary.BigEndian
)

// program is what signing needs to know about a Mach-O file.
type program struct {
	cpu        macho.Cpu
	minOS, sdk uint32
	commands   int // end of the load commands
	firstData  int // start of the first section, which the commands must not reach
	signature  int // offset of the signature command, or 0
	signedAt   int // where the signature it names starts
	linkedit   int // offset of the command for the last segment
	text, size uint64
}

var errNotProgram = errors.New("bundle: not a 64-bit macOS program")

func parse(b []byte) (program, error) {
	f, err := macho.NewFile(bytes.NewReader(b))
	if err != nil {
		return program{}, fmt.Errorf("%w: %w", errNotProgram, err)
	}
	if f.Magic != macho.Magic64 || f.Type != macho.TypeExec || f.ByteOrder != le {
		return program{}, errNotProgram
	}
	const header = 32
	p := program{cpu: f.Cpu, commands: header + int(f.Cmdsz), firstData: len(b)}
	at := header
	for _, l := range f.Loads {
		raw := l.Raw()
		switch le.Uint32(raw) {
		case loadSegment64:
			s, ok := l.(*macho.Segment)
			if !ok {
				return program{}, errNotProgram
			}
			switch s.Name {
			case "__TEXT":
				p.text, p.size = s.Offset, s.Filesz
			case "__LINKEDIT":
				p.linkedit = at
			}
		case loadBuildVersion:
			if len(raw) >= 20 {
				p.minOS, p.sdk = le.Uint32(raw[12:]), le.Uint32(raw[16:])
			}
		case loadMinVersion:
			if len(raw) >= 16 {
				p.minOS, p.sdk = le.Uint32(raw[8:]), le.Uint32(raw[12:])
			}
		case loadSignature:
			if len(raw) >= 16 {
				p.signature, p.signedAt = at, int(le.Uint32(raw[8:]))
			}
		}
		at += len(raw)
	}
	for _, s := range f.Sections {
		if s.Offset != 0 {
			p.firstData = min(p.firstData, int(s.Offset))
		}
	}
	if p.linkedit == 0 || p.size == 0 {
		return program{}, errNotProgram
	}
	return p, nil
}

// sign returns the program with an ad hoc signature for the bundle id, in
// place of any it has.
func sign(b []byte, id string, infoPlist, resources []byte) ([]byte, error) {
	p, err := parse(b)
	if err != nil {
		return nil, err
	}
	end := len(b)
	if p.signature != 0 {
		if p.signedAt < p.commands || p.signedAt > len(b) {
			return nil, errNotProgram
		}
		end = p.signedAt
	}
	end = (end + signatureAlign - 1) &^ (signatureAlign - 1)
	out := make([]byte, end, end+end/64)
	copy(out, b[:min(end, len(b))])
	if p.signature != 0 {
		// What follows the program proper was the old signature.
		clear(out[min(p.signedAt, len(out)):])
	} else {
		if p.commands+16 > p.firstData {
			return nil, errors.New("bundle: no room in the program for a signature")
		}
		p.signature = p.commands
		le.PutUint32(out[16:], le.Uint32(out[16:])+1)
		le.PutUint32(out[20:], le.Uint32(out[20:])+16)
		le.PutUint32(out[p.signature:], loadSignature)
		le.PutUint32(out[p.signature+4:], 16)
	}

	// Intel programs are hashed in the 4 KB pages they are loaded in, and
	// Apple silicon's in 16 KB ones.
	page := 4096
	if p.cpu == macho.CpuArm64 {
		page = 16384
	}
	pages := (end + page - 1) / page
	hashes := directorySize + len(id) + 1 + specialHashes*sha256.Size
	directory := hashes + pages*sha256.Size
	total := superBlobIndexSize + directory + 12 + 8
	room := (total + signatureAlign - 1) &^ (signatureAlign - 1)

	// The hashes cover the commands that say where the signature is, so those
	// are written first.
	le.PutUint32(out[p.signature+8:], uint32(end))
	le.PutUint32(out[p.signature+12:], uint32(room))
	seg := out[p.linkedit:]
	size := uint64(end+room) - le.Uint64(seg[40:])
	le.PutUint64(seg[32:], (size+linkeditAlign-1)&^(linkeditAlign-1))
	le.PutUint64(seg[48:], size)

	requirements := be.AppendUint32(be.AppendUint32(be.AppendUint32(nil, magicRequirements), 12), 0)
	s := out
	u32 := func(vs ...uint32) {
		for _, v := range vs {
			s = be.AppendUint32(s, v)
		}
	}
	u32(magicSuperBlob, uint32(total), 3)
	u32(0, superBlobIndexSize)
	u32(slotRequirements, uint32(superBlobIndexSize+directory))
	u32(slotCertificate, uint32(superBlobIndexSize+directory+12))

	u32(magicDirectory, uint32(directory), directoryVersion, flagAdHoc|flagRuntime)
	u32(uint32(hashes), directorySize, specialHashes, uint32(pages), uint32(end))
	s = append(s, sha256.Size, hashSHA256, 0, byte(bits.TrailingZeros(uint(page))))
	u32(0, 0, 0, 0) // spare, scatter, team, spare
	s = be.AppendUint64(s, 0)
	s = be.AppendUint64(s, p.text)
	s = be.AppendUint64(s, p.size)
	s = be.AppendUint64(s, mainBinary)
	u32(p.sdk, 0)
	s = append(s, id...)
	s = append(s, 0)
	for _, special := range [][]byte{resources, requirements, infoPlist} {
		h := sha256.Sum256(special)
		s = append(s, h[:]...)
	}
	for i := 0; i < end; i += page {
		h := sha256.Sum256(s[i:min(i+page, end)])
		s = append(s, h[:]...)
	}
	s = append(s, requirements...)
	u32(magicCertificate, 8)
	return append(s, make([]byte, end+room-len(s))...), nil
}

// split returns the programs in a universal file, or the file itself if it
// holds only one.
func split(b []byte) ([][]byte, error) {
	if len(b) < 4 || be.Uint32(b) != macho.MagicFat {
		return [][]byte{b}, nil
	}
	f, err := macho.NewFatFile(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotProgram, err)
	}
	var out [][]byte
	for _, a := range f.Arches {
		if uint64(a.Offset)+uint64(a.Size) > uint64(len(b)) {
			return nil, errNotProgram
		}
		out = append(out, b[a.Offset:a.Offset+a.Size])
	}
	return out, nil
}

// universal joins programs for different architectures into one file, each
// starting on a 16 KB boundary. A single one is left as it is.
func universal(programs [][]byte) ([]byte, error) {
	if len(programs) == 1 {
		return programs[0], nil
	}
	const align = 14
	out := be.AppendUint32(be.AppendUint32(nil, macho.MagicFat), uint32(len(programs)))
	at := 1 << align
	seen := map[uint32]bool{}
	for _, b := range programs {
		cpu := le.Uint32(b[4:])
		if seen[cpu] {
			return nil, errors.New("bundle: two programs for the same architecture")
		}
		seen[cpu] = true
		for _, v := range []uint32{cpu, le.Uint32(b[8:]), uint32(at), uint32(len(b)), align} {
			out = be.AppendUint32(out, v)
		}
		at = (at + len(b) + 1<<align - 1) &^ (1<<align - 1)
	}
	for _, b := range programs {
		out = append(out, make([]byte, -len(out)&(1<<align-1))...)
		out = append(out, b...)
	}
	return out, nil
}
