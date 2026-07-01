package cel

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	//"errors"
	"os"
	"os/user"
	"strconv"
	"strings"
	"syscall"

	"HOSTINGPLATFORM/cel/cel/log"
	"HOSTINGPLATFORM/cel/cel/pcode"
)

type SystemConstants struct {
	Prot     map[int]string
	MapFlags map[int]string
}

var (
	PROT_READ     = 1
	PROT_WRITE    = 2
	PROT_EXEC     = 4
	AT_FDCWD      = -100
	F_OK          = 0
	X_OK          = 1
	W_OK          = 2
	R_OK          = 4
	MAP_ANONYMOUS = 0x22
)

func (m *Machine) SyscallHandler() {
	syscallInfo := m.FillSyscallInfo()
	slog.Debug("Hooking syscall ", m.SyscallMap[syscallInfo.Id], "(", Hex(BtoI(syscallInfo.Arg1)), Hex(BtoI(syscallInfo.Arg2)), Hex(BtoI(syscallInfo.Arg3)), ")")
	defer func() {
		r := recover()
		if r != nil {
			m.Log.Error("undefined syscall", "info", syscallInfo)
		}
	}()
	reflect.ValueOf(m).MethodByName("Sys" + m.SyscallMap[syscallInfo.Id]).Call([]reflect.Value{reflect.ValueOf(syscallInfo)})
}

func (m *Machine) GetFd(fd uint) (int, *os.File, error) {
	var f *os.File
	var err error = nil
	var index int
	found := false
	for i, dsc := range m.FileDescriptors {
		if uint(dsc.Fd.Fd()) == fd {
			f = dsc.Fd
			found = true
			index = i
			break
		}
	}
	if found == false {
		return index, nil, errors.New("Cannot find file descriptor: ")
	}
	return index, f, err
}

type Syscall struct {
	Id         int
	Arg1       []byte
	Arg2       []byte
	Arg3       []byte
	Arg4       []byte
	Arg5       []byte
	Arg6       []byte
	RetVarnode *pcode.Varnode
}

func (m *Machine) FillSyscallInfo() Syscall {
	// XXX: Still need to getsycall ID and ret varnode from sleigh specs
	sycallIdReg, err := m.SlaSymbols.FindRegByName("RAX")
	if err != nil {
		log.Fatal("Couldn't find RAX reg in Sla Symbols")
	}
	syscallInfo := &Syscall{
		Id:         int(BtoI(m.GetReg(sycallIdReg))),
		RetVarnode: m.MakeRegNode(sycallIdReg),
	}

	argData := make([][]byte, 6)
	for i := range argData {
		argData[i] = make([]byte, pcode.ARCH_BYTES)
	}

	// read reg args first, once we run out, we'll start reading off the stack
	argIndex := 0
	for _, p := range m.SlaSymbols.SyscallPrototype {
		slog.Debug("arg: ", "name", p.Name)
		argData[argIndex] = m.GetReg(p)
		if p == &m.SlaSymbols.Sp {
			break
		}
		argIndex++
	}

	// read remaining args off stack
	for ; argIndex < 6; argIndex++ {
		slog.Debug("argindex", "idx", argIndex)
		argData[argIndex] = m.GetStackArg(uint(argIndex))
	}

	syscallInfo.Arg1 = argData[0]
	syscallInfo.Arg2 = argData[1]
	syscallInfo.Arg3 = argData[2]
	syscallInfo.Arg4 = argData[3]
	syscallInfo.Arg5 = argData[4]
	syscallInfo.Arg6 = argData[5]

	// // Fill register syscallInfo first
	// argIndex := 0
	// var p *pcode.SleighReg
	// for argIndex, p = range m.SlaSymbols.Prototype {
	// 	syscallInfo.Args = append(syscallInfo.Args, m.MakeRegNode(p))
	// 	if p == &m.SlaSymbols.Sp {
	// 		break
	// 	}
	// }

	// // Now everything else (assuming max 6 syscallInfo) is the stack
	// // Let's make some RAM varnodes for these guys
	// stackIndex := 0
	// for ; argIndex < (6 - len(m.SlaSymbols.Prototype) + 1); argIndex++ {
	// 	argData[argIndex] = m.GetStackArg(uint(argIndex))
	// 	stackArg := &pcode.Varnode{
	// 		Space:  pcode.VarnodeSpace(pcode.VARNODE_RAM),
	// 		Offset: uint(m.GetReg(&m.SlaSymbols.Sp)) - (stackIndex * int(pcode.ARCH_BYTES))),
	// 		Size:   pcode.ARCH_BYTES,
	// 	}
	// }

	return *syscallInfo

}

func (m *Machine) SysMmap(syscallInfo Syscall) {
	var err error
	var fixed bool
	var retVal []byte

	// syscallInfo := m.Arch.FillSyscallInfo()
	//syscallInfo.Arg

	addr := BtoI(syscallInfo.Arg1)
	size := BtoI(syscallInfo.Arg2)
	prot := BtoI(syscallInfo.Arg3)
	flags := BtoI(syscallInfo.Arg4)
	fd := BtoI(syscallInfo.Arg5)

	data := make([]byte, size)
	if int(flags) != MAP_ANONYMOUS {
		_, f, err := m.GetFd(fd)
		if err != nil {
			// XXX: Need to not hardcode this size as 8
			retVal = ItoB(0xffffffffffffffff, syscallInfo.RetVarnode.Size)
			m.Set(syscallInfo.RetVarnode, retVal)
			return
		}

		_, err = f.Read(data)
		if err != nil {
			retVal = ItoB(0xffffffffffffffff, syscallInfo.RetVarnode.Size)
			m.Set(syscallInfo.RetVarnode, retVal)
			return
		}

	}

	if addr == 0 {
		addr = 0x80000000
		addr, err = m.FindSpace(addr, size)
		if err != nil {
			retVal = ItoB(0xffffffffffffffff, syscallInfo.RetVarnode.Size)
			m.Set(syscallInfo.RetVarnode, retVal)
			return
		}
	}
	if flags == 0 {
		fixed = false
	} else {
		fixed = true
	}

	slog.Info(fmt.Sprintf("mmap - Addr: 0x%x Size: 0x%x\n", addr, size))
	addr, err = m.Map(uint64(addr), uint64(size), prot, fixed, "Mmapped region", "", data)
	if err != nil {
		retVal = ItoB(0xffffffffffffffff, syscallInfo.RetVarnode.Size)
		m.Set(syscallInfo.RetVarnode, retVal)
		return
	}

	//m.DumpPages()
	m.Set(syscallInfo.RetVarnode, ItoB(addr, syscallInfo.RetVarnode.Size))
	m.Fetch(addr, size)

	fmt.Println("-------------------------")
}

func (m *Machine) SysMunmap(syscallInfo Syscall) {
	addr := BtoI(syscallInfo.Arg1)
	size := BtoI(syscallInfo.Arg2)

	m.Unmap(addr, size)
	m.Set(syscallInfo.RetVarnode, []byte{0})
}

func (m *Machine) SysMprotect(syscallInfo Syscall) {
}

func (m *Machine) SysBrk(syscallInfo Syscall) {
}

func (m *Machine) SysOpen(syscallInfo Syscall) {
	pathname, err := m.GetString(BtoI(syscallInfo.Arg1))
	fmt.Println("PATHNAME: ", pathname)
	flags := BtoI(syscallInfo.Arg2)
	fmt.Println("Flags: ", flags)

	f, err := os.OpenFile(pathname, int(flags), 0666)
	if err != nil {
		log.Fatal("Open syscall could not open file", pathname)
	}

	fd := &FileDescriptor{
		PathName: pathname,
		Fd:       f,
	}
	m.FileDescriptors = append(m.FileDescriptors, fd)

	m.Set(syscallInfo.RetVarnode, ItoB(uint(f.Fd()), syscallInfo.RetVarnode.Size))
}

func (m *Machine) SysOpenat(syscallInfo Syscall) {
	dirfd := int(BtoI(syscallInfo.Arg1))
	pathname, err := m.GetString(BtoI(syscallInfo.Arg2))
	fmt.Println("PATHNAME: ", pathname)
	flags := BtoI(syscallInfo.Arg3)
	fmt.Println("Flags: ", flags)

	// use dirfd parameter if pathname is relative and not AT_FDCWD
	if string(pathname[0]) != "/" && dirfd != AT_FDCWD {
		// XXX Need to figure this part out
		slog.Info("Error with Openat not being fully implemented")
	}

	f, err := os.OpenFile(pathname, int(flags), 0666)
	if err != nil {
		log.Fatal("Open syscall could not open file", pathname)
	}

	fd := &FileDescriptor{
		PathName: pathname,
		Fd:       f,
	}

	m.FileDescriptors = append(m.FileDescriptors, fd)

	m.Set(syscallInfo.RetVarnode, ItoB(uint(f.Fd()), syscallInfo.RetVarnode.Size))
}

func (m *Machine) SysClose(syscallInfo Syscall) {
	fd := BtoI(syscallInfo.Arg1)

	index, f, err := m.GetFd(fd)
	if err != nil {
		log.Fatal("Close: could not find file descriptor ", fd)
	}

	f.Close()
	m.FileDescriptors = append(m.FileDescriptors[:index], m.FileDescriptors[index+1:]...)
}

func (m *Machine) SysRead(syscallInfo Syscall) {
	fd := BtoI(syscallInfo.Arg1)
	buf := BtoI(syscallInfo.Arg2)
	sz := syscallInfo.Arg3

	_, f, err := m.GetFd(fd)
	if err != nil {
		log.Fatal("Read: could not find file descriptor ", fd)
	}

	data := make([]byte, BtoI(sz))
	_, err = f.Read(data)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Read Data: ", string(data[:]))
	_, err = m.Write(buf, data)
	if err != nil {
		log.Fatal(err)
	}

	m.Set(syscallInfo.RetVarnode, sz)
}

func (m *Machine) SysWrite(syscallInfo Syscall) {
	fd := BtoI(syscallInfo.Arg1)
	buf := BtoI(syscallInfo.Arg2)
	sz := syscallInfo.Arg3

	data, err := m.Fetch(buf, BtoI(sz))
	if err != nil {
		log.Fatal(err)
	}

	_, f, err := m.GetFd(fd)
	if err != nil {
		log.Fatal("Write could not find file descriptor ", fd)
	}

	_, err = f.Write(data)
	if err != nil {
		log.Fatal(err)
	}

	m.Set(syscallInfo.RetVarnode, sz)
}

func (m *Machine) SysGetcwd(syscallInfo Syscall) {
	buf := syscallInfo.Arg1
	size := BtoI(syscallInfo.Arg2)

	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	data := []byte(cwd)

	if len(data) > int(size) {
		slog.Error("Getcwd: Length of path name is larger than buffer size")
		m.Set(syscallInfo.RetVarnode, []byte{0})
		return
	}

	_, err = m.Write(BtoI(buf), data)
	if err != nil {
		log.Fatal(err)
	}
	m.Set(syscallInfo.RetVarnode, buf)
}

func (m *Machine) SysPread64(syscallInfo Syscall) {
	fd := BtoI(syscallInfo.Arg1)
	buf := BtoI(syscallInfo.Arg2)
	count := syscallInfo.Arg3
	offset := BtoI(syscallInfo.Arg4)

	_, f, err := m.GetFd(fd)
	if err != nil {
		log.Fatal("Pread64: could not find file descriptor ", fd)
	}

	_, err = f.Seek(int64(offset), 0)
	if err != nil {
		log.Fatal(err)
	}

	data := make([]byte, BtoI(count))
	_, err = f.Read(data)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Data: ", string(data[:]))

	_, err = m.Write(buf, data)
	if err != nil {
		log.Fatal(err)
	}

	m.Set(syscallInfo.RetVarnode, count)
}

func (m *Machine) SysPwrite64(syscallInfo Syscall) {
	fd := BtoI(syscallInfo.Arg1)
	buf := BtoI(syscallInfo.Arg2)
	count := syscallInfo.Arg3
	offset := BtoI(syscallInfo.Arg4)

	data, err := m.Fetch(buf, BtoI(count))
	if err != nil {
		log.Fatal(err)
	}

	_, f, err := m.GetFd(fd)
	if err != nil {
		log.Fatal("Write could not find file descriptor ", fd)
	}

	_, err = f.Seek(int64(offset), 0)
	if err != nil {
		log.Fatal(err)
	}

	_, err = f.Write(data)
	if err != nil {
		log.Fatal(err)
	}

	m.Set(syscallInfo.RetVarnode, count)
}

func (m *Machine) SysAccess(syscallInfo Syscall) {
	pathname, err := m.GetString(BtoI(syscallInfo.Arg1))
	mode := BtoI(syscallInfo.Arg2)

	var retVal []byte
	var requestedPerms string

	info, err := os.Stat(pathname)
	if err != nil {
		fmt.Println(err)
		retVal = ItoB(0xffffffffffffffff, syscallInfo.RetVarnode.Size)
		m.Set(syscallInfo.RetVarnode, retVal)
		return
	}
	filePerms := info.Mode().String()
	fileUser := info.Sys().(*syscall.Stat_t).Uid
	fileGroup := info.Sys().(*syscall.Stat_t).Gid

	userPerms := filePerms[1:4]
	groupPerms := filePerms[4:7]
	otherPerms := filePerms[7:10]

	procUid := os.Getuid()
	procUser, err := user.LookupId(strconv.FormatInt(int64(procUid), 10))
	procGroups, err := procUser.GroupIds()
	if err != nil {
		log.Fatal(err)
	}

	isFileOwner := false
	if int(fileUser) == procUid {
		isFileOwner = true
	}

	isInGroup := false
	for _, group := range procGroups {
		grp, err := strconv.ParseUint(group, 10, 32)
		if err != nil {
			log.Fatal(err)
		}
		if uint32(grp) == fileGroup {
			isInGroup = true
		}
	}

	switch int(mode) {
	case R_OK:
		requestedPerms = "r"
	case W_OK:
		requestedPerms = "w"
	case X_OK:
		requestedPerms = "x"
	}
	if (isFileOwner && strings.Contains(userPerms, requestedPerms)) || (isInGroup && strings.Contains(groupPerms, requestedPerms)) || strings.Contains(otherPerms, requestedPerms) || int(mode) == F_OK {
		retVal = []byte{0}
	} else {
		retVal = ItoB(0xffffffffffffffff, syscallInfo.RetVarnode.Size)
	}

	m.Set(syscallInfo.RetVarnode, retVal)
}
