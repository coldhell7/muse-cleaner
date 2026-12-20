package win32

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// Minimal COM automation (IDispatch) support via ole32/oleaut32, stdlib only.
// Members are resolved by name at runtime with GetIDsOfNames, so no
// interface-specific vtable layouts or DISPIDs are hard-coded.

var (
	ole32    = syscall.NewLazyDLL("ole32.dll")
	oleaut32 = syscall.NewLazyDLL("oleaut32.dll")

	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procSysAllocString   = oleaut32.NewProc("SysAllocString")
	procSysFreeString    = oleaut32.NewProc("SysFreeString")
	procVariantClear     = oleaut32.NewProc("VariantClear")
)

// GUID is a COM GUID.
type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// IIDIDispatch is the IDispatch interface ID.
var IIDIDispatch = GUID{0x00020400, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}

// IIDIUnknown is the IUnknown interface ID.
var IIDIUnknown = GUID{0x00000000, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}

// IIDIEnumVariant is the IEnumVARIANT interface ID.
var IIDIEnumVariant = GUID{0x00020404, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}

const (
	vtEmpty    = 0
	vtI4       = 3
	vtBStr     = 8
	vtDispatch = 9
	vtBool     = 11
	vtUnknown  = 13

	dispatchMethod      = 1
	dispatchPropertyGet = 2
	dispatchPropertyPut = 4
	dispidPropertyPut   = -3
	coinitApartment     = 2
	clsctxInprocServer  = 1
	localeUserDefault   = 0x400
)

// Variant is a COM VARIANT (24 bytes to cover the DECIMAL union member).
type Variant struct {
	vt       uint16
	reserved [3]uint16
	val      unsafe.Pointer
	extra    uintptr
}

// BSTR allocates a COM BSTR; free with FreeBSTR.
func BSTR(s string) unsafe.Pointer {
	p, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(utf16Ptr(s))))
	var out unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&out)) = p
	return out
}

// FreeBSTR releases a BSTR.
func FreeBSTR(p unsafe.Pointer) {
	if p != nil {
		procSysFreeString.Call(uintptr(p))
	}
}

func bstrToString(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	// BSTR length (bytes) sits 4 bytes before the character data.
	length := *(*uint32)(unsafe.Add(p, -4))
	u16 := unsafe.Slice((*uint16)(p), length/2)
	return utf16Str(u16)
}

// VariantString builds a VT_BSTR variant (caller clears with Clear).
func VariantString(s string) Variant {
	return Variant{vt: vtBStr, val: BSTR(s)}
}

// VariantInt builds a VT_I4 variant.
func VariantInt(v int32) Variant {
	out := Variant{vt: vtI4}
	*(*uint32)(unsafe.Pointer(&out.val)) = uint32(v)
	return out
}

// VariantBool builds a VT_BOOL variant.
func VariantBool(b bool) Variant {
	out := Variant{vt: vtBool}
	if b {
		*(*uint16)(unsafe.Pointer(&out.val)) = 0xFFFF
	}
	return out
}

// VariantDispatch builds a VT_DISPATCH variant referencing a dispatch object.
func VariantDispatch(d *Dispatch) Variant {
	return Variant{vt: vtDispatch, val: d.ptr}
}

// Clear releases variant resources (BSTR/dispatch ref).
func (v *Variant) Clear() {
	procVariantClear.Call(uintptr(unsafe.Pointer(v)))
}

// AsString reads a VT_BSTR variant.
func (v *Variant) AsString() string {
	if v.vt != vtBStr {
		return ""
	}
	return bstrToString(v.val)
}

// AsInt reads a VT_I4 variant.
func (v *Variant) AsInt() int32 {
	if v.vt != vtI4 {
		return 0
	}
	return int32(uint32(uintptr(v.val)))
}

// AsBool reads a VT_BOOL variant.
func (v *Variant) AsBool() bool {
	return v.vt == vtBool && v.val != nil
}

// AsDispatch wraps a VT_DISPATCH variant result (ownership transfers).
func (v *Variant) AsDispatch() *Dispatch {
	if v.vt != vtDispatch || v.val == nil {
		return nil
	}
	d := &Dispatch{ptr: v.val}
	v.vt = vtEmpty
	v.val = nil
	return d
}

// AsUnknown wraps a VT_UNKNOWN or VT_DISPATCH variant result (ownership transfers).
func (v *Variant) AsUnknown() *Dispatch {
	if (v.vt != vtUnknown && v.vt != vtDispatch) || v.val == nil {
		return nil
	}
	d := &Dispatch{ptr: v.val}
	v.vt = vtEmpty
	v.val = nil
	return d
}

// Dispatch wraps an IDispatch* COM object.
type Dispatch struct {
	ptr unsafe.Pointer
}

func vtable(ptr unsafe.Pointer) []uintptr {
	vtbl := *(*unsafe.Pointer)(ptr)
	// 32 slots covers IUnknown, IDispatch, IPersistFile, and IShellLinkW (up to index 20+).
	return unsafe.Slice((*uintptr)(vtbl), 32)
}

func (d *Dispatch) call(idx int, args ...uintptr) uintptr {
	fn := vtable(d.ptr)[idx]
	all := append([]uintptr{uintptr(d.ptr)}, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

// Release drops the COM reference.
func (d *Dispatch) Release() {
	if d != nil && d.ptr != nil {
		d.call(2)
		d.ptr = nil
	}
}

// QueryInterface returns another interface of the object as a raw pointer.
func (d *Dispatch) QueryInterface(iid GUID) (unsafe.Pointer, error) {
	var out unsafe.Pointer
	hr := d.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&out)))
	if int32(hr) < 0 {
		return nil, fmt.Errorf("QueryInterface failed: 0x%08x", uint32(hr))
	}
	return out, nil
}

func (d *Dispatch) dispID(name string) (int32, error) {
	namePtr := utf16Ptr(name)
	names := []*uint16{namePtr}
	var id int32
	hr := d.call(5, uintptr(unsafe.Pointer(&IIDIUnknown)), uintptr(unsafe.Pointer(&names[0])), 1, localeUserDefault, uintptr(unsafe.Pointer(&id)))
	if int32(hr) < 0 {
		return 0, fmt.Errorf("GetIDsOfNames(%s) failed: 0x%08x", name, uint32(hr))
	}
	return id, nil
}

type dispParams struct {
	rgvarg            *Variant
	rgdispidNamedArgs *int32
	cArgs             uint32
	cNamedArgs        uint32
}

func (d *Dispatch) invoke(name string, flags uint16, args []Variant, namedPut bool) (Variant, error) {
	id, err := d.dispID(name)
	if err != nil {
		return Variant{}, err
	}
	// COM expects arguments in reverse order.
	rev := make([]Variant, len(args))
	for i, a := range args {
		rev[len(args)-1-i] = a
	}
	params := dispParams{cArgs: uint32(len(rev))}
	if len(rev) > 0 {
		params.rgvarg = &rev[0]
	}
	putID := int32(dispidPropertyPut)
	if namedPut {
		params.rgdispidNamedArgs = &putID
		params.cNamedArgs = 1
	}
	var result Variant
	hr := d.call(6, uintptr(uint32(id)), uintptr(unsafe.Pointer(&IIDIUnknown)), localeUserDefault, uintptr(flags), uintptr(unsafe.Pointer(&params)), uintptr(unsafe.Pointer(&result)), 0, 0)
	if int32(hr) < 0 {
		return Variant{}, fmt.Errorf("Invoke(%s) failed: 0x%08x", name, uint32(hr))
	}
	return result, nil
}

// Get reads a property.
func (d *Dispatch) Get(name string) (Variant, error) {
	return d.invoke(name, dispatchPropertyGet, nil, false)
}

// Put writes a property.
func (d *Dispatch) Put(name string, value Variant) error {
	res, err := d.invoke(name, dispatchPropertyPut, []Variant{value}, true)
	if err == nil {
		res.Clear()
	}
	return err
}

// Call invokes a method.
func (d *Dispatch) Call(name string, args ...Variant) (Variant, error) {
	return d.invoke(name, dispatchMethod, args, false)
}

// GetString reads a string property.
func (d *Dispatch) GetString(name string) (string, error) {
	v, err := d.Get(name)
	if err != nil {
		return "", err
	}
	defer v.Clear()
	return v.AsString(), nil
}

// GetInt reads an integer property.
func (d *Dispatch) GetInt(name string) (int32, error) {
	v, err := d.Get(name)
	if err != nil {
		return 0, err
	}
	defer v.Clear()
	return v.AsInt(), nil
}

// GetBool reads a boolean property.
func (d *Dispatch) GetBool(name string) (bool, error) {
	v, err := d.Get(name)
	if err != nil {
		return false, err
	}
	defer v.Clear()
	return v.AsBool(), nil
}

// GetDispatch reads an object property.
func (d *Dispatch) GetDispatch(name string) (*Dispatch, error) {
	v, err := d.Get(name)
	if err != nil {
		return nil, err
	}
	sub := v.AsDispatch()
	if sub == nil {
		return nil, fmt.Errorf("property %s is not an object", name)
	}
	return sub, nil
}

// EnumDispatches enumerates a COM collection via _NewEnum/IEnumVARIANT.
func (d *Dispatch) EnumDispatches() ([]*Dispatch, error) {
	enumVar, err := d.Get("_NewEnum")
	if err != nil {
		return nil, err
	}
	unk := enumVar.AsUnknown()
	if unk == nil {
		enumVar.Clear()
		return nil, fmt.Errorf("_NewEnum is not an object")
	}
	enumPtr, err := unk.QueryInterface(IIDIEnumVariant)
	unk.Release()
	if err != nil {
		return nil, err
	}
	enum := &Dispatch{ptr: enumPtr}
	defer enum.Release()
	var out []*Dispatch
	for {
		var item Variant
		var fetched uint32
		hr := enum.call(3, 1, uintptr(unsafe.Pointer(&item)), uintptr(unsafe.Pointer(&fetched))) // IEnumVARIANT::Next
		if int32(hr) < 0 {
			return nil, fmt.Errorf("IEnumVARIANT::Next failed: 0x%08x", uint32(hr))
		}
		if fetched == 0 {
			break // S_FALSE: enumeration complete
		}
		if sub := item.AsDispatch(); sub != nil {
			out = append(out, sub)
		} else if unk := item.AsUnknown(); unk != nil {
			// Collections may legally yield VT_UNKNOWN items; upgrade them
			// to IDispatch instead of silently dropping them.
			p, err := unk.QueryInterface(IIDIDispatch)
			unk.Release()
			if err != nil {
				return nil, err
			}
			out = append(out, &Dispatch{ptr: p})
		} else {
			item.Clear()
		}
	}
	return out, nil
}

// InitCOMApartment initializes a single-threaded COM apartment on the
// calling OS thread (caller should runtime.LockOSThread) and returns a
// cleanup function.
func InitCOMApartment() func() {
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartment)
	if int32(hr) < 0 {
		return func() {}
	}
	return func() { procCoUninitialize.Call() }
}

// COMSession pins the goroutine to an OS thread with COM initialized.
type COMSession struct{}

// NewCOMSession initializes COM (apartment threaded) on a locked OS thread.
func NewCOMSession() (*COMSession, error) {
	runtime.LockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartment)
	if int32(hr) < 0 {
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("CoInitializeEx failed: 0x%08x", uint32(hr))
	}
	return &COMSession{}, nil
}

// Close uninitializes COM and unlocks the thread.
func (s *COMSession) Close() {
	procCoUninitialize.Call()
	runtime.UnlockOSThread()
}

// CreateDispatch creates a COM object by CLSID and returns its IDispatch.
func (s *COMSession) CreateDispatch(clsid GUID) (*Dispatch, error) {
	var out unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, clsctxInprocServer, uintptr(unsafe.Pointer(&IIDIDispatch)), uintptr(unsafe.Pointer(&out)))
	if int32(hr) < 0 {
		return nil, fmt.Errorf("CoCreateInstance failed: 0x%08x", uint32(hr))
	}
	return &Dispatch{ptr: out}, nil
}

// CreateInterface creates a COM object by CLSID and returns a raw interface
// pointer for the requested IID (caller releases via ReleaseRaw).
func (s *COMSession) CreateInterface(clsid, iid GUID) (unsafe.Pointer, error) {
	var out unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, clsctxInprocServer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&out)))
	if int32(hr) < 0 {
		return nil, fmt.Errorf("CoCreateInstance failed: 0x%08x", uint32(hr))
	}
	return out, nil
}

// ReleaseRaw releases a raw COM interface pointer.
func ReleaseRaw(ptr unsafe.Pointer) {
	if ptr == nil {
		return
	}
	d := &Dispatch{ptr: ptr}
	d.Release()
}

// CallRaw invokes a vtable method on a raw COM interface pointer.
func CallRaw(ptr unsafe.Pointer, idx int, args ...uintptr) uintptr {
	d := &Dispatch{ptr: ptr}
	return d.call(idx, args...)
}
