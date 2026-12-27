package gleam

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Value represents a runtime Gleam value inside the BEAM VM simulator, Step Debugger, and REPL.
type Value interface {
	TypeString() string
	Inspect() string
}

type IntVal struct{ V int64 }

func (v IntVal) TypeString() string { return "Int" }
func (v IntVal) Inspect() string    { return strconv.FormatInt(v.V, 10) }

type FloatVal struct{ V float64 }

func (v FloatVal) TypeString() string { return "Float" }
func (v FloatVal) Inspect() string {
	s := strconv.FormatFloat(v.V, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

type StringVal struct{ V string }

func (v StringVal) TypeString() string { return "String" }
func (v StringVal) Inspect() string    { return quoteGleamString(v.V) }

type BoolVal struct{ V bool }

func (v BoolVal) TypeString() string { return "Bool" }
func (v BoolVal) Inspect() string {
	if v.V {
		return "True"
	}
	return "False"
}

type NilVal struct{}

func (NilVal) TypeString() string { return "Nil" }
func (NilVal) Inspect() string    { return "Nil" }

type TupleVal struct{ Elements []Value }

func (v TupleVal) TypeString() string {
	var ts []string
	for _, el := range v.Elements {
		ts = append(ts, el.TypeString())
	}
	return "#(" + strings.Join(ts, ", ") + ")"
}
func (v TupleVal) Inspect() string {
	var es []string
	for _, el := range v.Elements {
		es = append(es, el.Inspect())
	}
	return "#(" + strings.Join(es, ", ") + ")"
}

type ListVal struct{ Elements []Value }

func (v ListVal) TypeString() string {
	if len(v.Elements) == 0 {
		return "List(a)"
	}
	return "List(" + v.Elements[0].TypeString() + ")"
}
func (v ListVal) Inspect() string {
	var es []string
	for _, el := range v.Elements {
		es = append(es, el.Inspect())
	}
	return "[" + strings.Join(es, ", ") + "]"
}

type BitArrayVal struct{ Bytes []byte }

func (BitArrayVal) TypeString() string { return "BitArray" }
func (v BitArrayVal) Inspect() string {
	var parts []string
	for _, b := range v.Bytes {
		parts = append(parts, strconv.Itoa(int(b)))
	}
	return "<<" + strings.Join(parts, ", ") + ">>"
}

type ADTVal struct {
	TypeName string
	Variant  string
	Fields   []Value
	Labels   []string
}

func (v ADTVal) TypeString() string {
	if v.TypeName != "" {
		return v.TypeName
	}
	return v.Variant
}
func (v ADTVal) Inspect() string {
	if len(v.Fields) == 0 {
		return v.Variant
	}
	var parts []string
	for i, f := range v.Fields {
		if i < len(v.Labels) && v.Labels[i] != "" {
			parts = append(parts, v.Labels[i]+": "+f.Inspect())
		} else {
			parts = append(parts, f.Inspect())
		}
	}
	return fmt.Sprintf("%s(%s)", v.Variant, strings.Join(parts, ", "))
}

type DictVal struct {
	Entries map[string][2]Value // keyInspect -> [key, val]
}

func (DictVal) TypeString() string { return "Dict(k, v)" }
func (d DictVal) Inspect() string {
	var keys []string
	for k := range d.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var items []string
	for _, k := range keys {
		pair := d.Entries[k]
		items = append(items, fmt.Sprintf("#(%s, %s)", pair[0].Inspect(), pair[1].Inspect()))
	}
	return "dict.from_list([" + strings.Join(items, ", ") + "])"
}

type PidVal struct{ ID string }

func (PidVal) TypeString() string { return "Pid" }
func (p PidVal) Inspect() string  { return fmt.Sprintf("Pid(%s)", p.ID) }

type SubjectVal struct {
	ID       int
	OwnerPID string
	Ch       chan Value
}

func (SubjectVal) TypeString() string { return "Subject(msg)" }
func (s SubjectVal) Inspect() string  { return fmt.Sprintf("Subject(%s, #%d)", s.OwnerPID, s.ID) }

type ClosureVal struct {
	Name   string
	CallFn func(args []Value) (Value, error)
}

func (c ClosureVal) TypeString() string { return "fn(...) -> a" }
func (c ClosureVal) Inspect() string    { return fmt.Sprintf("//fn(%s)", c.Name) }

func valuesEqual(a, b Value) bool {
	if a == nil || b == nil {
		return a == b
	}
	switch x := a.(type) {
	case IntVal:
		y, ok := b.(IntVal)
		return ok && x.V == y.V
	case FloatVal:
		y, ok := b.(FloatVal)
		return ok && x.V == y.V
	case StringVal:
		y, ok := b.(StringVal)
		return ok && x.V == y.V
	case BoolVal:
		y, ok := b.(BoolVal)
		return ok && x.V == y.V
	case NilVal:
		_, ok := b.(NilVal)
		return ok
	case PidVal:
		y, ok := b.(PidVal)
		return ok && x.ID == y.ID
	case TupleVal:
		y, ok := b.(TupleVal)
		if !ok || len(x.Elements) != len(y.Elements) {
			return false
		}
		for i := range x.Elements {
			if !valuesEqual(x.Elements[i], y.Elements[i]) {
				return false
			}
		}
		return true
	case ListVal:
		y, ok := b.(ListVal)
		if !ok || len(x.Elements) != len(y.Elements) {
			return false
		}
		for i := range x.Elements {
			if !valuesEqual(x.Elements[i], y.Elements[i]) {
				return false
			}
		}
		return true
	case BitArrayVal:
		y, ok := b.(BitArrayVal)
		if !ok || len(x.Bytes) != len(y.Bytes) {
			return false
		}
		for i := range x.Bytes {
			if x.Bytes[i] != y.Bytes[i] {
				return false
			}
		}
		return true
	case ADTVal:
		y, ok := b.(ADTVal)
		if !ok || x.Variant != y.Variant || len(x.Fields) != len(y.Fields) {
			return false
		}
		for i := range x.Fields {
			if !valuesEqual(x.Fields[i], y.Fields[i]) {
				return false
			}
		}
		return true
	case DictVal:
		y, ok := b.(DictVal)
		if !ok || len(x.Entries) != len(y.Entries) {
			return false
		}
		for k, pairA := range x.Entries {
			pairB, exists := y.Entries[k]
			if !exists || !valuesEqual(pairA[1], pairB[1]) {
				return false
			}
		}
		return true
	default:
		return a.Inspect() == b.Inspect()
	}
}

// BeamProcessSnapshot captures live BEAM scheduler process telemetry for the IDE's BEAM Inspector!
type BeamProcessSnapshot struct {
	PID              string `json:"pid"`
	Name             string `json:"name"`
	Status           string `json:"status"` // "RUNNING", "WAITING", "COMPLETED", "CRASHED"
	Linked           bool   `json:"linked"`
	Reductions       int64  `json:"reductions"`
	MessagesSent     int64  `json:"messagesSent"`
	MessagesReceived int64  `json:"messagesReceived"`
	MailboxQueued    int    `json:"mailboxQueued"`
	LastMessage      string `json:"lastMessage,omitempty"`
}

// ExecutionResult holds output, return value, duration, and BEAM telemetry from running Gleam code.
type ExecutionResult struct {
	Target        TargetMode            `json:"target"`
	Engine        string                `json:"engine"`
	Success       bool                  `json:"success"`
	ExitCode      int                   `json:"exitCode"`
	Stdout        string                `json:"stdout"`
	Stderr        string                `json:"stderr,omitempty"`
	ReturnValue   string                `json:"returnValue"`
	ReturnType    string                `json:"returnType"`
	DurationMs    float64               `json:"durationMs"`
	BeamProcesses []BeamProcessSnapshot `json:"beamProcesses,omitempty"`
}

// BeamVM executes Gleam ASTs natively in Go with goroutine-backed BEAM actors & interactive debugging.
type BeamVM struct {
	pa          *ProjectAnalysis
	target      TargetMode
	mu          sync.Mutex
	stdout      strings.Builder
	stderr      strings.Builder
	pidSeq      int64
	subjSeq     int64
	processes   map[string]*beamProc
	procOrder   []string
	stepBudget  int64
	maxSteps    int64
	debugHook   *DebugController
}

type beamProc struct {
	pid          string
	name         string
	status       string
	linked       bool
	reductions   int64
	msgSent      int64
	msgRecv      int64
	lastMsg      string
	subjects     []*SubjectVal
}

type evalEnv struct {
	parent *evalEnv
	vars   map[string]Value
}

func newEvalEnv(parent *evalEnv) *evalEnv {
	return &evalEnv{parent: parent, vars: map[string]Value{}}
}

func (e *evalEnv) set(k string, v Value) {
	e.vars[k] = v
}

func (e *evalEnv) get(k string) (Value, bool) {
	for cur := e; cur != nil; cur = cur.parent {
		if v, ok := cur.vars[k]; ok {
			return v, true
		}
	}
	return nil, false
}

func (e *evalEnv) flatten() []DebugVar {
	seen := map[string]bool{}
	var out []DebugVar
	for cur := e; cur != nil; cur = cur.parent {
		for k, v := range cur.vars {
			if !seen[k] && !strings.HasPrefix(k, "_") {
				seen[k] = true
				out = append(out, valueToDebugVar(k, v))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// NewBeamVM creates a new Gleam / BEAM runtime VM for the given ProjectAnalysis.
func NewBeamVM(pa *ProjectAnalysis, target TargetMode) *BeamVM {
	vm := &BeamVM{
		pa:        pa,
		target:    target,
		pidSeq:    79,
		processes: map[string]*beamProc{},
		maxSteps:  2_500_000,
	}
	return vm
}

func (vm *BeamVM) spawnProcRecord(name string, linked bool) string {
	seq := atomic.AddInt64(&vm.pidSeq, 1)
	pid := fmt.Sprintf("<0.%d.0>", seq)
	vm.mu.Lock()
	defer vm.mu.Unlock()
	vm.processes[pid] = &beamProc{
		pid:    pid,
		name:   name,
		status: "RUNNING",
		linked: linked,
	}
	vm.procOrder = append(vm.procOrder, pid)
	return pid
}

func (vm *BeamVM) addReduction(pid string) error {
	steps := atomic.AddInt64(&vm.stepBudget, 1)
	if steps > vm.maxSteps {
		return fmt.Errorf("execution step limit (%d reductions) exceeded — possible infinite recursion", vm.maxSteps)
	}
	vm.mu.Lock()
	if p, ok := vm.processes[pid]; ok {
		p.reductions++
	}
	vm.mu.Unlock()
	return nil
}

func (vm *BeamVM) snapshotProcesses() []BeamProcessSnapshot {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	var out []BeamProcessSnapshot
	for _, pid := range vm.procOrder {
		p := vm.processes[pid]
		queued := 0
		for _, s := range p.subjects {
			queued += len(s.Ch)
		}
		out = append(out, BeamProcessSnapshot{
			PID:              p.pid,
			Name:             p.name,
			Status:           p.status,
			Linked:           p.linked,
			Reductions:       p.reductions,
			MessagesSent:     p.msgSent,
			MessagesReceived: p.msgRecv,
			MailboxQueued:    queued,
			LastMessage:      p.lastMsg,
		})
	}
	return out
}

// RunFunction executes `modName.fnName()` and captures stdout, return value, and BEAM process telemetry.
func (vm *BeamVM) RunFunction(modName, fnName string) ExecutionResult {
	start := time.Now()
	mod, ok := vm.pa.Modules[modName]
	if !ok {
		return ExecutionResult{
			Target:   vm.target,
			Engine:   "Gleam Studio BEAM Runtime (Go)",
			Success:  false,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("Entry module '%s' not found", modName),
		}
	}
	var entryFn *FnDecl
	for _, fd := range mod.Functions {
		if fd.Name == fnName {
			entryFn = fd
			break
		}
	}
	if entryFn == nil {
		return ExecutionResult{
			Target:   vm.target,
			Engine:   "Gleam Studio BEAM Runtime (Go)",
			Success:  false,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("Function '%s.%s' not found", modName, fnName),
		}
	}

	rootPID := vm.spawnProcRecord(modName+":"+fnName+"/0", true)
	val, err := vm.invokeFnDecl(rootPID, mod, entryFn, nil)
	dur := float64(time.Since(start).Microseconds()) / 1000.0

	vm.mu.Lock()
	if p, ok := vm.processes[rootPID]; ok {
		if err != nil {
			p.status = "CRASHED"
		} else {
			p.status = "COMPLETED"
		}
	}
	stdout := vm.stdout.String()
	stderr := vm.stderr.String()
	vm.mu.Unlock()

	if err != nil {
		if stderr != "" {
			stderr += "\n"
		}
		stderr += err.Error()
		return ExecutionResult{
			Target:        vm.target,
			Engine:        "Gleam Studio BEAM Runtime (Go)",
			Success:       false,
			ExitCode:      1,
			Stdout:        stdout,
			Stderr:        stderr,
			DurationMs:    dur,
			BeamProcesses: vm.snapshotProcesses(),
		}
	}
	if val == nil {
		val = NilVal{}
	}
	return ExecutionResult{
		Target:        vm.target,
		Engine:        "Gleam Studio BEAM Runtime (Go)",
		Success:       true,
		ExitCode:      0,
		Stdout:        stdout,
		Stderr:        stderr,
		ReturnValue:   val.Inspect(),
		ReturnType:    val.TypeString(),
		DurationMs:    dur,
		BeamProcesses: vm.snapshotProcesses(),
	}
}

func (vm *BeamVM) invokeFnDecl(pid string, mod *Module, fd *FnDecl, args []Value) (Value, error) {
	if err := vm.addReduction(pid); err != nil {
		return nil, err
	}

	// Check @external implementations for the active target
	for _, ext := range fd.Externals {
		if ext.Target == vm.target {
			return vm.evalExternalCall(pid, mod, fd, ext, args)
		}
	}
	if fd.Body == nil {
		return nil, fmt.Errorf("function '%s.%s' has no implementation for target '%s'", mod.Name, fd.Name, vm.target)
	}

	env := newEvalEnv(nil)
	for i, param := range fd.Params {
		var argVal Value = NilVal{}
		if i < len(args) {
			argVal = args[i]
		}
		if !param.Discard && param.Name != "_" {
			env.set(param.Name, argVal)
		}
	}

	if vm.debugHook != nil {
		vm.debugHook.pushFrame(StackFrame{
			Function: fd.Name,
			Module:   mod.Name,
			File:     mod.File,
			Line:     fd.NameSpan.Start.Line,
		})
		defer vm.debugHook.popFrame()
	}

	return vm.evalBlockStmts(pid, mod, fd.Body.Stmts, env)
}

func (vm *BeamVM) evalBlockStmts(pid string, mod *Module, stmts []Expr, env *evalEnv) (Value, error) {
	var last Value = NilVal{}
	for i := 0; i < len(stmts); i++ {
		st := stmts[i]
		if vm.debugHook != nil {
			if err := vm.debugHook.onStatement(vm, mod.File, st.GetSpan().Start.Line, env); err != nil {
				return nil, err
			}
		}

		// Desugar `use` statement!
		if u, ok := st.(*UseExpr); ok {
			rest := stmts[i+1:]
			cb := ClosureVal{
				Name: "use_callback",
				CallFn: func(cbArgs []Value) (Value, error) {
					cbEnv := newEvalEnv(env)
					for pi, pat := range u.Patterns {
						var v Value = NilVal{}
						if pi < len(cbArgs) {
							v = cbArgs[pi]
						}
						if !matchAndBindPattern(pat, v, cbEnv) {
							return nil, fmt.Errorf("use pattern failed to match %s", v.Inspect())
						}
					}
					return vm.evalBlockStmts(pid, mod, rest, cbEnv)
				},
			}
			return vm.evalCallWithExtraArg(pid, mod, u.Call, cb, env)
		}

		if letE, ok := st.(*LetExpr); ok {
			val, err := vm.evalExpr(pid, mod, letE.Value, env)
			if err != nil {
				return nil, err
			}
			if !matchAndBindPatternWithMod(letE.Pattern, val, env, mod) {
				customMsg := ""
				if letE.Message != nil {
					if mv, mErr := vm.evalExpr(pid, mod, letE.Message, env); mErr == nil {
						if sv, ok := mv.(StringVal); ok {
							customMsg = ": " + sv.V
						} else {
							customMsg = ": " + mv.Inspect()
						}
					}
				}
				return nil, fmt.Errorf("let assert pattern match failed at %s:%d for value %s%s", mod.File, letE.Span.Start.Line, val.Inspect(), customMsg)
			}
			last = val
			continue
		}

		val, err := vm.evalExpr(pid, mod, st, env)
		if err != nil {
			return nil, err
		}
		last = val
	}
	return last, nil
}

func (vm *BeamVM) evalCallWithExtraArg(pid string, mod *Module, callExpr Expr, extra Value, env *evalEnv) (Value, error) {
	if c, ok := callExpr.(*CallExpr); ok {
		var args []Value
		for _, a := range c.Args {
			v, err := vm.evalExpr(pid, mod, a.Value, env)
			if err != nil {
				return nil, err
			}
			args = append(args, v)
		}
		args = append(args, extra)
		return vm.applyCallee(pid, mod, c.Callee, args, nil, env)
	}
	fnVal, err := vm.evalExpr(pid, mod, callExpr, env)
	if err != nil {
		return nil, err
	}
	if cl, ok := fnVal.(ClosureVal); ok {
		return cl.CallFn([]Value{extra})
	}
	return nil, fmt.Errorf("use target is not callable")
}

func (vm *BeamVM) evalExpr(pid string, mod *Module, expr Expr, env *evalEnv) (Value, error) {
	if expr == nil {
		return NilVal{}, nil
	}
	if err := vm.addReduction(pid); err != nil {
		return nil, err
	}

	switch x := expr.(type) {
	case *IntLit:
		return IntVal{V: x.Value}, nil
	case *FloatLit:
		return FloatVal{V: x.Value}, nil
	case *StringLit:
		return StringVal{V: x.Value}, nil
	case *BoolLit:
		return BoolVal{V: x.Value}, nil
	case *NilLit:
		return NilVal{}, nil
	case *BlockExpr:
		return vm.evalBlockStmts(pid, mod, x.Stmts, newEvalEnv(env))

	case *VarExpr:
		if x.IsConstructor {
			return vm.constructADT(mod, x.Name, nil, nil), nil
		}
		if v, ok := env.get(x.Name); ok {
			return v, nil
		}
		// Module constant
		for _, cd := range mod.Consts {
			if cd.Name == x.Name {
				return vm.evalExpr(pid, mod, cd.Value, env)
			}
		}
		// Module function as first-class closure
		for _, fd := range mod.Functions {
			if fd.Name == x.Name {
				decl := fd
				return ClosureVal{
					Name: mod.Name + "." + decl.Name,
					CallFn: func(args []Value) (Value, error) {
						return vm.invokeFnDecl(pid, mod, decl, args)
					},
				}, nil
			}
		}
		// Unqualified imported function/constructor
		for _, imp := range mod.Imports {
			for _, uq := range imp.Unqual {
				name := uq.Name
				if uq.Alias != "" {
					name = uq.Alias
				}
				if name == x.Name {
					return vm.resolveRemoteValue(pid, imp.ModulePath, uq.Name)
				}
			}
		}
		if x.Name == "echo" {
			return ClosureVal{
				Name: "echo",
				CallFn: func(args []Value) (Value, error) {
					if len(args) == 0 {
						return NilVal{}, nil
					}
					vm.printLine(args[0].Inspect())
					return args[0], nil
				},
			}, nil
		}
		return nil, fmt.Errorf("unbound identifier '%s' at %s:%d", x.Name, mod.File, x.Span.Start.Line)

	case *UnaryExpr:
		v, err := vm.evalExpr(pid, mod, x.Expr, env)
		if err != nil {
			return nil, err
		}
		switch x.Op {
		case "!":
			b, ok := v.(BoolVal)
			if !ok {
				return nil, fmt.Errorf("'!' expects Bool")
			}
			return BoolVal{V: !b.V}, nil
		case "-":
			if iv, ok := v.(IntVal); ok {
				return IntVal{V: -iv.V}, nil
			}
			if fv, ok := v.(FloatVal); ok {
				return FloatVal{V: -fv.V}, nil
			}
			return nil, fmt.Errorf("'-' expects Int or Float")
		case "-.":
			if fv, ok := v.(FloatVal); ok {
				return FloatVal{V: -fv.V}, nil
			}
			return nil, fmt.Errorf("'-.' expects Float")
		}

	case *BinaryExpr:
		if x.Op == "&&" {
			lv, err := vm.evalExpr(pid, mod, x.Left, env)
			if err != nil {
				return nil, err
			}
			if b, ok := lv.(BoolVal); ok && !b.V {
				return BoolVal{V: false}, nil
			}
			return vm.evalExpr(pid, mod, x.Right, env)
		}
		if x.Op == "||" {
			lv, err := vm.evalExpr(pid, mod, x.Left, env)
			if err != nil {
				return nil, err
			}
			if b, ok := lv.(BoolVal); ok && b.V {
				return BoolVal{V: true}, nil
			}
			return vm.evalExpr(pid, mod, x.Right, env)
		}
		lv, err := vm.evalExpr(pid, mod, x.Left, env)
		if err != nil {
			return nil, err
		}
		rv, err := vm.evalExpr(pid, mod, x.Right, env)
		if err != nil {
			return nil, err
		}
		return evalBinaryValues(x.Op, lv, rv)

	case *PipeExpr:
		lhs, err := vm.evalExpr(pid, mod, x.Left, env)
		if err != nil {
			return nil, err
		}
		if ec, ok := x.Right.(*EchoExpr); ok && ec.Value == nil {
			header := fmt.Sprintf("[%s:%d]", mod.File, ec.Span.Start.Line)
			if ec.Message != nil {
				if mv, mErr := vm.evalExpr(pid, mod, ec.Message, env); mErr == nil {
					if sv, isStr := mv.(StringVal); isStr {
						header = fmt.Sprintf("[%s:%d %s]", mod.File, ec.Span.Start.Line, sv.V)
					} else {
						header = fmt.Sprintf("[%s:%d %s]", mod.File, ec.Span.Start.Line, mv.Inspect())
					}
				}
			}
			vm.printLine(fmt.Sprintf("%s %s", header, lhs.Inspect()))
			return lhs, nil
		}
		if call, ok := x.Right.(*CallExpr); ok {
			var args []Value
			var labels []string
			if call.HasCapture {
				for _, a := range call.Args {
					labels = append(labels, a.Label)
					if a.Capture {
						args = append(args, lhs)
					} else {
						v, err := vm.evalExpr(pid, mod, a.Value, env)
						if err != nil {
							return nil, err
						}
						args = append(args, v)
					}
				}
			} else {
				args = append(args, lhs)
				labels = append(labels, "")
				for _, a := range call.Args {
					labels = append(labels, a.Label)
					v, err := vm.evalExpr(pid, mod, a.Value, env)
					if err != nil {
						return nil, err
					}
					args = append(args, v)
				}
			}
			return vm.applyCallee(pid, mod, call.Callee, args, labels, env)
		}
		return vm.applyCallee(pid, mod, x.Right, []Value{lhs}, nil, env)

	case *FieldAccessExpr:
		if v, isVar := x.Target.(*VarExpr); isVar && !v.IsConstructor {
			for _, imp := range mod.Imports {
				if imp.Alias == v.Name {
					return vm.resolveRemoteValue(pid, imp.ModulePath, x.Field)
				}
			}
		}
		tv, err := vm.evalExpr(pid, mod, x.Target, env)
		if err != nil {
			return nil, err
		}
		if x.IsTupleIndex {
			tup, ok := tv.(TupleVal)
			if !ok || x.TupleIndex < 0 || x.TupleIndex >= len(tup.Elements) {
				return nil, fmt.Errorf("tuple index .%d out of range", x.TupleIndex)
			}
			return tup.Elements[x.TupleIndex], nil
		}
		if adt, ok := tv.(ADTVal); ok {
			for i, lbl := range adt.Labels {
				if lbl == x.Field && i < len(adt.Fields) {
					return adt.Fields[i], nil
				}
			}
		}
		return nil, fmt.Errorf("cannot access field '.%s' on %s", x.Field, tv.Inspect())

	case *RecordUpdateExpr:
		baseVal, err := vm.evalExpr(pid, mod, x.Spread, env)
		if err != nil {
			return nil, err
		}
		adt, ok := baseVal.(ADTVal)
		if !ok {
			return nil, fmt.Errorf("record update requires a custom type value")
		}
		newFields := make([]Value, len(adt.Fields))
		copy(newFields, adt.Fields)
		for _, uf := range x.Fields {
			fv, err := vm.evalExpr(pid, mod, uf.Value, env)
			if err != nil {
				return nil, err
			}
			for i, lbl := range adt.Labels {
				if lbl == uf.Label && i < len(newFields) {
					newFields[i] = fv
				}
			}
		}
		return ADTVal{TypeName: adt.TypeName, Variant: adt.Variant, Fields: newFields, Labels: adt.Labels}, nil

	case *CallExpr:
		if x.HasCapture {
			return ClosureVal{
				Name: "captured_fn",
				CallFn: func(cArgs []Value) (Value, error) {
					var capVal Value = NilVal{}
					if len(cArgs) > 0 {
						capVal = cArgs[0]
					}
					var args []Value
					var labels []string
					for _, a := range x.Args {
						labels = append(labels, a.Label)
						if a.Capture {
							args = append(args, capVal)
						} else {
							v, err := vm.evalExpr(pid, mod, a.Value, env)
							if err != nil {
								return nil, err
							}
							args = append(args, v)
						}
					}
					return vm.applyCallee(pid, mod, x.Callee, args, labels, env)
				},
			}, nil
		}
		var args []Value
		var labels []string
		for _, a := range x.Args {
			labels = append(labels, a.Label)
			v, err := vm.evalExpr(pid, mod, a.Value, env)
			if err != nil {
				return nil, err
			}
			args = append(args, v)
		}
		return vm.applyCallee(pid, mod, x.Callee, args, labels, env)

	case *TupleExpr:
		var els []Value
		for _, el := range x.Elements {
			v, err := vm.evalExpr(pid, mod, el, env)
			if err != nil {
				return nil, err
			}
			els = append(els, v)
		}
		return TupleVal{Elements: els}, nil

	case *ListExpr:
		var els []Value
		for _, el := range x.Elements {
			v, err := vm.evalExpr(pid, mod, el, env)
			if err != nil {
				return nil, err
			}
			els = append(els, v)
		}
		if x.Tail != nil {
			tv, err := vm.evalExpr(pid, mod, x.Tail, env)
			if err != nil {
				return nil, err
			}
			if tailList, ok := tv.(ListVal); ok {
				els = append(els, tailList.Elements...)
			}
		}
		return ListVal{Elements: els}, nil

	case *BitArrayExpr:
		var buf []byte
		for _, seg := range x.Segments {
			v, err := vm.evalExpr(pid, mod, seg.Value, env)
			if err != nil {
				return nil, err
			}
			switch sv := v.(type) {
			case IntVal:
				bitWidth := 8
				for _, opt := range seg.Options {
					if n, err := strconv.Atoi(opt.Name); err == nil && n > 0 {
						bitWidth = n
					} else if opt.Name == "size" && opt.Arg != nil {
						if av, aErr := vm.evalExpr(pid, mod, opt.Arg, env); aErr == nil {
							if iv, ok := av.(IntVal); ok && iv.V > 0 {
								bitWidth = int(iv.V)
							}
						}
					}
				}
				byteCount := (bitWidth + 7) / 8
				isLittle := hasBitOpt(seg.Options, "little")
				for bi := 0; bi < byteCount; bi++ {
					shift := uint((byteCount - 1 - bi) * 8)
					if isLittle {
						shift = uint(bi * 8)
					}
					buf = append(buf, byte((sv.V>>shift)&0xff))
				}
			case StringVal:
				buf = append(buf, []byte(sv.V)...)
			case BitArrayVal:
				buf = append(buf, sv.Bytes...)
			case ListVal:
				for _, el := range sv.Elements {
					if iv, ok := el.(IntVal); ok {
						buf = append(buf, byte(iv.V&0xff))
					}
				}
			}
		}
		return BitArrayVal{Bytes: buf}, nil

	case *FnLitExpr:
		captured := env
		fnLit := x
		return ClosureVal{
			Name: "anon_fn",
			CallFn: func(args []Value) (Value, error) {
				fnEnv := newEvalEnv(captured)
				for i, p := range fnLit.Params {
					var av Value = NilVal{}
					if i < len(args) {
						av = args[i]
					}
					if !p.Discard && p.Name != "_" {
						fnEnv.set(p.Name, av)
					}
				}
				return vm.evalBlockStmts(pid, mod, fnLit.Body.Stmts, fnEnv)
			},
		}, nil

	case *CaseExpr:
		var subjs []Value
		for _, s := range x.Subjects {
			sv, err := vm.evalExpr(pid, mod, s, env)
			if err != nil {
				return nil, err
			}
			subjs = append(subjs, sv)
		}
		for _, cl := range x.Clauses {
			for _, alt := range cl.Patterns {
				if len(alt) != len(subjs) {
					continue
				}
				clEnv := newEvalEnv(env)
				matched := true
				for j := range alt {
					if !matchAndBindPatternWithMod(alt[j], subjs[j], clEnv, mod) {
						matched = false
						break
					}
				}
				if !matched {
					continue
				}
				if cl.Guard != nil {
					gv, err := vm.evalExpr(pid, mod, cl.Guard, clEnv)
					if err != nil {
						return nil, err
					}
					if b, ok := gv.(BoolVal); !ok || !b.V {
						continue
					}
				}
				return vm.evalExpr(pid, mod, cl.Body, clEnv)
			}
		}
		return nil, fmt.Errorf("inexhaustive case match at %s:%d", mod.File, x.Span.Start.Line)

	case *TodoExpr:
		msg := "unimplemented todo"
		if x.Message != nil {
			if mv, err := vm.evalExpr(pid, mod, x.Message, env); err == nil {
				if sv, ok := mv.(StringVal); ok {
					msg = sv.V
				}
			}
		}
		return nil, fmt.Errorf("todo panic at %s:%d: %s", mod.File, x.Span.Start.Line, msg)

	case *PanicExpr:
		msg := "explicit panic"
		if x.Message != nil {
			if mv, err := vm.evalExpr(pid, mod, x.Message, env); err == nil {
				if sv, ok := mv.(StringVal); ok {
					msg = sv.V
				}
			}
		}
		return nil, fmt.Errorf("panic at %s:%d: %s", mod.File, x.Span.Start.Line, msg)

	case *EchoExpr:
		var v Value = NilVal{}
		if x.Value != nil {
			var err error
			v, err = vm.evalExpr(pid, mod, x.Value, env)
			if err != nil {
				return nil, err
			}
		}
		header := fmt.Sprintf("[%s:%d]", mod.File, x.Span.Start.Line)
		if x.Message != nil {
			if mv, mErr := vm.evalExpr(pid, mod, x.Message, env); mErr == nil {
				if sv, isStr := mv.(StringVal); isStr {
					header = fmt.Sprintf("[%s:%d %s]", mod.File, x.Span.Start.Line, sv.V)
				} else {
					header = fmt.Sprintf("[%s:%d %s]", mod.File, x.Span.Start.Line, mv.Inspect())
				}
			}
		}
		vm.printLine(fmt.Sprintf("%s %s", header, v.Inspect()))
		return v, nil
	}

	return NilVal{}, nil
}

func (vm *BeamVM) applyCallee(pid string, mod *Module, callee Expr, args []Value, labels []string, env *evalEnv) (Value, error) {
	// Constructor call
	if v, ok := callee.(*VarExpr); ok && v.IsConstructor {
		return vm.constructADT(mod, v.Name, args, labels), nil
	}
	// Qualified call `io.println(...)` or `other_mod.func(...)`
	if fa, ok := callee.(*FieldAccessExpr); ok {
		if v, isVar := fa.Target.(*VarExpr); isVar && !v.IsConstructor {
			for _, imp := range mod.Imports {
				if imp.Alias == v.Name {
					if fa.IsConstructor {
						if tMod, exists := vm.lookupModule(imp.ModulePath); exists {
							return vm.constructADT(tMod, fa.Field, args, labels), nil
						}
						return vm.constructADT(mod, fa.Field, args, labels), nil
					}
					return vm.callModuleFunction(pid, imp.ModulePath, fa.Field, args)
				}
			}
		}
	}
	// Local module function call with label reordering
	if v, ok := callee.(*VarExpr); ok && !v.IsConstructor {
		if _, inScope := env.get(v.Name); !inScope {
			for _, fd := range mod.Functions {
				if fd.Name == v.Name {
					ordered := reorderRuntimeArgs(fd.Params, args, labels)
					return vm.invokeFnDecl(pid, mod, fd, ordered)
				}
			}
		}
	}

	fnVal, err := vm.evalExpr(pid, mod, callee, env)
	if err != nil {
		return nil, err
	}
	if cl, ok := fnVal.(ClosureVal); ok {
		return cl.CallFn(args)
	}
	return nil, fmt.Errorf("expression %s is not a function", fnVal.Inspect())
}

func reorderRuntimeArgs(params []Param, args []Value, labels []string) []Value {
	if len(labels) != len(args) || len(params) != len(args) {
		return args
	}
	hasLbl := false
	for _, l := range labels {
		if l != "" {
			hasLbl = true
			break
		}
	}
	if !hasLbl {
		return args
	}
	byLabel := map[string]Value{}
	var pos []Value
	for i, a := range args {
		if labels[i] != "" {
			byLabel[labels[i]] = a
		} else {
			pos = append(pos, a)
		}
	}
	out := make([]Value, 0, len(args))
	pIdx := 0
	for _, p := range params {
		if p.Label != "" {
			if v, ok := byLabel[p.Label]; ok {
				out = append(out, v)
				continue
			}
		}
		if pIdx < len(pos) {
			out = append(out, pos[pIdx])
			pIdx++
		}
	}
	if len(out) != len(args) {
		return args
	}
	return out
}

func (vm *BeamVM) constructADT(mod *Module, ctorName string, args []Value, callLabels []string) ADTVal {
	if ctorName == "Ok" || ctorName == "Error" {
		return ADTVal{TypeName: "Result", Variant: ctorName, Fields: args}
	}
	if ctorName == "Some" || ctorName == "None" {
		return ADTVal{TypeName: "Option", Variant: ctorName, Fields: args}
	}

	buildFromVariant := func(typeName string, v Variant) ADTVal {
		var defLabels []string
		var fakeParams []Param
		for _, f := range v.Fields {
			defLabels = append(defLabels, f.Label)
			fakeParams = append(fakeParams, Param{Label: f.Label, Name: f.Label})
		}
		ordered := reorderRuntimeArgs(fakeParams, args, callLabels)
		return ADTVal{
			TypeName: typeName,
			Variant:  v.Name,
			Fields:   ordered,
			Labels:   defLabels,
		}
	}

	if mod != nil {
		for _, td := range mod.Types {
			for _, v := range td.Variants {
				if v.Name == ctorName {
					return buildFromVariant(td.Name, v)
				}
			}
		}
		if vm.pa != nil {
			if cm, ok := vm.pa.Constructors[mod.Name+"."+ctorName]; ok {
				return buildFromVariant(cm.TypeName, cm.Variant)
			}
			// Check unqualified imported constructors (including aliased imports)
			for _, imp := range mod.Imports {
				for _, uq := range imp.Unqual {
					localName := uq.Name
					if uq.Alias != "" {
						localName = uq.Alias
					}
					if localName == ctorName {
						if cm, ok := vm.pa.Constructors[imp.ModulePath+"."+uq.Name]; ok {
							return buildFromVariant(cm.TypeName, cm.Variant)
						}
					}
				}
			}
		}
	}

	// Fallback scan across all indexed constructors in ProjectAnalysis
	if vm.pa != nil {
		for key, cm := range vm.pa.Constructors {
			if strings.HasSuffix(key, "."+ctorName) {
				return buildFromVariant(cm.TypeName, cm.Variant)
			}
		}
	}
	return ADTVal{TypeName: ctorName, Variant: ctorName, Fields: args, Labels: callLabels}
}

func (vm *BeamVM) lookupModule(modPath string) (*Module, bool) {
	if vm.pa == nil {
		return nil, false
	}
	if m, ok := vm.pa.Modules[modPath]; ok {
		return m, true
	}
	if m, ok := vm.pa.ExternalModules[modPath]; ok {
		return m, true
	}
	return nil, false
}

func (vm *BeamVM) resolveRemoteValue(pid, modPath, member string) (Value, error) {
	if modPath == "gleam/option" && (member == "Some" || member == "None") {
		if member == "None" {
			return ADTVal{TypeName: "Option", Variant: "None"}, nil
		}
		return ClosureVal{
			Name: "option.Some",
			CallFn: func(args []Value) (Value, error) {
				return ADTVal{TypeName: "Option", Variant: "Some", Fields: args}, nil
			},
		}, nil
	}
	if modPath == "gleam/dynamic/decode" {
		switch member {
		case "string", "int", "float", "bool", "bit_array", "dynamic":
			return ADTVal{TypeName: "Decoder", Variant: "Decoder", Fields: []Value{StringVal{V: member}}}, nil
		}
	}
	// External-First runtime resolution: if workspace or synced package provides a Gleam constant, constructor, or pure-Gleam body, run it directly!
	if tMod, ok := vm.lookupModule(modPath); ok {
		for _, cd := range tMod.Consts {
			if cd.Name == member {
				return vm.evalExpr(pid, tMod, cd.Value, newEvalEnv(nil))
			}
		}
		for _, fd := range tMod.Functions {
			if fd.Name == member {
				if fd.Body != nil {
					decl := fd
					return ClosureVal{
						Name: modPath + "." + member,
						CallFn: func(args []Value) (Value, error) {
							return vm.invokeFnDecl(pid, tMod, decl, args)
						},
					}, nil
				}
				if _, isStd := stdlibRegistry[modPath]; !isStd {
					decl := fd
					return ClosureVal{
						Name: modPath + "." + member,
						CallFn: func(args []Value) (Value, error) {
							return vm.invokeFnDecl(pid, tMod, decl, args)
						},
					}, nil
				}
			}
		}
		for _, td := range tMod.Types {
			for _, vr := range td.Variants {
				if vr.Name == member {
					if len(vr.Fields) == 0 {
						return vm.constructADT(tMod, member, nil, nil), nil
					}
					variantName := member
					return ClosureVal{
						Name: modPath + "." + variantName,
						CallFn: func(args []Value) (Value, error) {
							return vm.constructADT(tMod, variantName, args, nil), nil
						},
					}, nil
				}
			}
		}
	}
	if _, isStd := stdlibRegistry[modPath]; isStd {
		return ClosureVal{
			Name: modPath + "." + member,
			CallFn: func(args []Value) (Value, error) {
				return vm.callStdlib(pid, modPath, member, args)
			},
		}, nil
	}
	return nil, fmt.Errorf("unknown symbol '%s.%s'", modPath, member)
}

func (vm *BeamVM) callModuleFunction(pid, modPath, fnName string, args []Value) (Value, error) {
	if tMod, ok := vm.lookupModule(modPath); ok {
		for _, fd := range tMod.Functions {
			if fd.Name == fnName {
				if fd.Body != nil {
					return vm.invokeFnDecl(pid, tMod, fd, args)
				}
				if _, isStd := stdlibRegistry[modPath]; !isStd {
					return vm.invokeFnDecl(pid, tMod, fd, args)
				}
			}
		}
	}
	if _, isStd := stdlibRegistry[modPath]; isStd {
		return vm.callStdlib(pid, modPath, fnName, args)
	}
	return nil, fmt.Errorf("unknown function '%s.%s'", modPath, fnName)
}

func (vm *BeamVM) printLine(s string) {
	vm.mu.Lock()
	vm.stdout.WriteString(s + "\n")
	vm.mu.Unlock()
}

func (vm *BeamVM) printRaw(s string) {
	vm.mu.Lock()
	vm.stdout.WriteString(s)
	vm.mu.Unlock()
}

// evalExternalCall executes Erlang / BEAM FFI bindings natively in Go when running in BEAM Mode!
func (vm *BeamVM) evalExternalCall(pid string, mod *Module, fd *FnDecl, ext ExternalAttr, args []Value) (Value, error) {
	key := ext.Module + ":" + ext.Function
	switch key {
	case "erlang:system_info":
		return StringVal{V: "OTP 27 [erts-15.2] [64-bit] [smp:async-threads] (Gleam Studio BEAM Engine)"}, nil
	case "erlang:self":
		return PidVal{ID: pid}, nil
	case "erlang:monotonic_time", "os:system_time":
		return IntVal{V: time.Now().UnixMilli()}, nil
	default:
		// Smart BEAM FFI handler for workspace *_ffi Erlang modules!
		switch ext.Function {
		case "runtime_info", "target_banner", "platform_info":
			return StringVal{V: fmt.Sprintf("BEAM Virtual Machine (OTP 27 / Process %s / %d schedulers)", pid, runtime.NumCPU())}, nil
		case "target_name":
			return StringVal{V: "erlang"}, nil
		case "now_ms", "timestamp_ms":
			return IntVal{V: time.Now().UnixMilli()}, nil
		case "scheduler_count", "cpu_cores":
			return IntVal{V: int64(runtime.NumCPU())}, nil
		case "current_pid":
			return StringVal{V: pid}, nil
		}
		if fd.Body != nil {
			// Fallback to Gleam body if provided alongside @external
			env := newEvalEnv(nil)
			for i, p := range fd.Params {
				if i < len(args) && !p.Discard {
					env.set(p.Name, args[i])
				}
			}
			return vm.evalBlockStmts(pid, mod, fd.Body.Stmts, env)
		}
		return StringVal{V: fmt.Sprintf("<BEAM FFI %s:%s/%d @ %s>", ext.Module, ext.Function, len(args), pid)}, nil
	}
}

func (vm *BeamVM) callStdlib(pid, modPath, fn string, args []Value) (Value, error) {
	okVal := func(v Value) Value { return ADTVal{TypeName: "Result", Variant: "Ok", Fields: []Value{v}} }
	errNil := func() Value { return ADTVal{TypeName: "Result", Variant: "Error", Fields: []Value{NilVal{}}} }
	someVal := func(v Value) Value { return ADTVal{TypeName: "Option", Variant: "Some", Fields: []Value{v}} }
	noneVal := func() Value { return ADTVal{TypeName: "Option", Variant: "None"} }

	switch modPath {
	case "gleam/io":
		switch fn {
		case "println":
			if s, ok := args[0].(StringVal); ok {
				vm.printLine(s.V)
			} else {
				vm.printLine(args[0].Inspect())
			}
			return NilVal{}, nil
		case "print":
			if s, ok := args[0].(StringVal); ok {
				vm.printRaw(s.V)
			} else {
				vm.printRaw(args[0].Inspect())
			}
			return NilVal{}, nil
		case "println_error":
			vm.mu.Lock()
			if s, ok := args[0].(StringVal); ok {
				vm.stderr.WriteString(s.V + "\n")
			} else {
				vm.stderr.WriteString(args[0].Inspect() + "\n")
			}
			vm.mu.Unlock()
			return NilVal{}, nil
		case "debug":
			vm.printLine(args[0].Inspect())
			return args[0], nil
		}

	case "gleam/int":
		switch fn {
		case "to_string":
			return StringVal{V: strconv.FormatInt(args[0].(IntVal).V, 10)}, nil
		case "parse":
			n, err := strconv.ParseInt(strings.TrimSpace(args[0].(StringVal).V), 10, 64)
			if err != nil {
				return errNil(), nil
			}
			return okVal(IntVal{V: n}), nil
		case "to_float":
			return FloatVal{V: float64(args[0].(IntVal).V)}, nil
		case "max":
			a, b := args[0].(IntVal).V, args[1].(IntVal).V
			if a > b {
				return IntVal{V: a}, nil
			}
			return IntVal{V: b}, nil
		case "min":
			a, b := args[0].(IntVal).V, args[1].(IntVal).V
			if a < b {
				return IntVal{V: a}, nil
			}
			return IntVal{V: b}, nil
		case "clamp":
			x, lo, hi := args[0].(IntVal).V, args[1].(IntVal).V, args[2].(IntVal).V
			if x < lo {
				x = lo
			}
			if x > hi {
				x = hi
			}
			return IntVal{V: x}, nil
		case "absolute_value":
			x := args[0].(IntVal).V
			if x < 0 {
				x = -x
			}
			return IntVal{V: x}, nil
		case "sum":
			var sum int64
			for _, el := range args[0].(ListVal).Elements {
				sum += el.(IntVal).V
			}
			return IntVal{V: sum}, nil
		case "product":
			var prod int64 = 1
			for _, el := range args[0].(ListVal).Elements {
				prod *= el.(IntVal).V
			}
			return IntVal{V: prod}, nil
		case "is_even":
			return BoolVal{V: args[0].(IntVal).V%2 == 0}, nil
		case "is_odd":
			return BoolVal{V: args[0].(IntVal).V%2 != 0}, nil
		case "power":
			return okVal(FloatVal{V: math.Pow(float64(args[0].(IntVal).V), args[1].(FloatVal).V)}), nil
		case "random":
			mx := args[0].(IntVal).V
			if mx <= 0 {
				return IntVal{V: 0}, nil
			}
			return IntVal{V: rand.Int63n(mx)}, nil
		}

	case "gleam/float":
		switch fn {
		case "to_string":
			return StringVal{V: args[0].Inspect()}, nil
		case "parse":
			f, err := strconv.ParseFloat(strings.TrimSpace(args[0].(StringVal).V), 64)
			if err != nil {
				return errNil(), nil
			}
			return okVal(FloatVal{V: f}), nil
		case "round":
			return IntVal{V: int64(math.Round(args[0].(FloatVal).V))}, nil
		case "truncate":
			return IntVal{V: int64(args[0].(FloatVal).V)}, nil
		case "ceiling":
			return FloatVal{V: math.Ceil(args[0].(FloatVal).V)}, nil
		case "floor":
			return FloatVal{V: math.Floor(args[0].(FloatVal).V)}, nil
		}

	case "gleam/string":
		switch fn {
		case "is_empty":
			return BoolVal{V: args[0].(StringVal).V == ""}, nil
		case "length":
			return IntVal{V: int64(len([]rune(args[0].(StringVal).V)))}, nil
		case "byte_size":
			return IntVal{V: int64(len(args[0].(StringVal).V))}, nil
		case "uppercase":
			return StringVal{V: strings.ToUpper(args[0].(StringVal).V)}, nil
		case "lowercase":
			return StringVal{V: strings.ToLower(args[0].(StringVal).V)}, nil
		case "capitalise":
			rs := []rune(args[0].(StringVal).V)
			if len(rs) == 0 {
				return StringVal{V: ""}, nil
			}
			return StringVal{V: strings.ToUpper(string(rs[:1])) + strings.ToLower(string(rs[1:]))}, nil
		case "trim":
			return StringVal{V: strings.TrimSpace(args[0].(StringVal).V)}, nil
		case "trim_start", "trim_left":
			return StringVal{V: strings.TrimLeft(args[0].(StringVal).V, " \t\r\n")}, nil
		case "trim_end", "trim_right":
			return StringVal{V: strings.TrimRight(args[0].(StringVal).V, " \t\r\n")}, nil
		case "drop_start", "drop_left":
			rs := []rune(args[0].(StringVal).V)
			n := int(args[1].(IntVal).V)
			if n <= 0 {
				return StringVal{V: string(rs)}, nil
			}
			if n >= len(rs) {
				return StringVal{V: ""}, nil
			}
			return StringVal{V: string(rs[n:])}, nil
		case "drop_end", "drop_right":
			rs := []rune(args[0].(StringVal).V)
			n := int(args[1].(IntVal).V)
			if n <= 0 {
				return StringVal{V: string(rs)}, nil
			}
			if n >= len(rs) {
				return StringVal{V: ""}, nil
			}
			return StringVal{V: string(rs[:len(rs)-n])}, nil
		case "slice":
			rs := []rune(args[0].(StringVal).V)
			idx := int(args[1].(IntVal).V)
			ln := int(args[2].(IntVal).V)
			if ln <= 0 || len(rs) == 0 {
				return StringVal{V: ""}, nil
			}
			if idx < 0 {
				idx = len(rs) + idx
			}
			if idx < 0 {
				idx = 0
			}
			if idx >= len(rs) {
				return StringVal{V: ""}, nil
			}
			end := idx + ln
			if end > len(rs) {
				end = len(rs)
			}
			return StringVal{V: string(rs[idx:end])}, nil
		case "crop":
			s, sub := args[0].(StringVal).V, args[1].(StringVal).V
			pos := strings.Index(s, sub)
			if pos < 0 {
				return StringVal{V: s}, nil
			}
			return StringVal{V: s[pos:]}, nil
		case "split":
			parts := strings.Split(args[0].(StringVal).V, args[1].(StringVal).V)
			var els []Value
			for _, p := range parts {
				els = append(els, StringVal{V: p})
			}
			return ListVal{Elements: els}, nil
		case "split_once":
			s, sep := args[0].(StringVal).V, args[1].(StringVal).V
			if sep == "" {
				return okVal(TupleVal{Elements: []Value{StringVal{V: ""}, StringVal{V: s}}}), nil
			}
			pos := strings.Index(s, sep)
			if pos < 0 {
				return errNil(), nil
			}
			return okVal(TupleVal{Elements: []Value{
				StringVal{V: s[:pos]},
				StringVal{V: s[pos+len(sep):]},
			}}), nil
		case "join":
			var strs []string
			for _, el := range args[0].(ListVal).Elements {
				strs = append(strs, el.(StringVal).V)
			}
			return StringVal{V: strings.Join(strs, args[1].(StringVal).V)}, nil
		case "concat":
			var sb strings.Builder
			for _, el := range args[0].(ListVal).Elements {
				sb.WriteString(el.(StringVal).V)
			}
			return StringVal{V: sb.String()}, nil
		case "replace":
			return StringVal{V: strings.ReplaceAll(args[0].(StringVal).V, args[1].(StringVal).V, args[2].(StringVal).V)}, nil
		case "contains":
			return BoolVal{V: strings.Contains(args[0].(StringVal).V, args[1].(StringVal).V)}, nil
		case "starts_with":
			return BoolVal{V: strings.HasPrefix(args[0].(StringVal).V, args[1].(StringVal).V)}, nil
		case "ends_with":
			return BoolVal{V: strings.HasSuffix(args[0].(StringVal).V, args[1].(StringVal).V)}, nil
		case "repeat":
			n := int(args[1].(IntVal).V)
			if n <= 0 {
				return StringVal{V: ""}, nil
			}
			return StringVal{V: strings.Repeat(args[0].(StringVal).V, n)}, nil
		case "reverse":
			rs := []rune(args[0].(StringVal).V)
			for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
				rs[i], rs[j] = rs[j], rs[i]
			}
			return StringVal{V: string(rs)}, nil
		case "inspect":
			return StringVal{V: args[0].Inspect()}, nil
		case "append":
			return StringVal{V: args[0].(StringVal).V + args[1].(StringVal).V}, nil
		case "pad_start", "pad_left":
			s := args[0].(StringVal).V
			target := int(args[1].(IntVal).V)
			pad := args[2].(StringVal).V
			for len([]rune(s)) < target && pad != "" {
				s = pad + s
			}
			return StringVal{V: s}, nil
		case "pad_end", "pad_right":
			s := args[0].(StringVal).V
			target := int(args[1].(IntVal).V)
			pad := args[2].(StringVal).V
			for len([]rune(s)) < target && pad != "" {
				s = s + pad
			}
			return StringVal{V: s}, nil
		case "first":
			rs := []rune(args[0].(StringVal).V)
			if len(rs) == 0 {
				return errNil(), nil
			}
			return okVal(StringVal{V: string(rs[0])}), nil
		case "last":
			rs := []rune(args[0].(StringVal).V)
			if len(rs) == 0 {
				return errNil(), nil
			}
			return okVal(StringVal{V: string(rs[len(rs)-1])}), nil
		case "pop_grapheme":
			rs := []rune(args[0].(StringVal).V)
			if len(rs) == 0 {
				return errNil(), nil
			}
			return okVal(TupleVal{Elements: []Value{StringVal{V: string(rs[0])}, StringVal{V: string(rs[1:])}}}), nil
		case "to_graphemes":
			rs := []rune(args[0].(StringVal).V)
			out := make([]Value, len(rs))
			for i, r := range rs {
				out[i] = StringVal{V: string(r)}
			}
			return ListVal{Elements: out}, nil
		case "to_option":
			s := args[0].(StringVal).V
			if s == "" {
				return noneVal(), nil
			}
			return someVal(StringVal{V: s}), nil
		}

	case "gleam/list":
		switch fn {
		case "is_empty":
			return BoolVal{V: len(args[0].(ListVal).Elements) == 0}, nil
		case "map":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			var out []Value
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				out = append(out, r)
			}
			return ListVal{Elements: out}, nil
		case "filter":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			var out []Value
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if b, ok := r.(BoolVal); ok && b.V {
					out = append(out, el)
				}
			}
			return ListVal{Elements: out}, nil
		case "filter_map":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			var out []Value
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if adt, ok := r.(ADTVal); ok && adt.Variant == "Ok" && len(adt.Fields) > 0 {
					out = append(out, adt.Fields[0])
				}
			}
			return ListVal{Elements: out}, nil
		case "flat_map":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			var out []Value
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if sub, ok := r.(ListVal); ok {
					out = append(out, sub.Elements...)
				}
			}
			return ListVal{Elements: out}, nil
		case "find_map":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if adt, ok := r.(ADTVal); ok && adt.Variant == "Ok" && len(adt.Fields) > 0 {
					return okVal(adt.Fields[0]), nil
				}
			}
			return errNil(), nil
		case "try_map":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			var out []Value
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				adt := r.(ADTVal)
				if adt.Variant != "Ok" {
					return adt, nil
				}
				out = append(out, adt.Fields[0])
			}
			return okVal(ListVal{Elements: out}), nil
		case "try_fold":
			xs, acc, cb := args[0].(ListVal).Elements, args[1], args[2].(ClosureVal)
			for _, el := range xs {
				r, err := cb.CallFn([]Value{acc, el})
				if err != nil {
					return nil, err
				}
				adt := r.(ADTVal)
				if adt.Variant != "Ok" {
					return adt, nil
				}
				acc = adt.Fields[0]
			}
			return okVal(acc), nil
		case "try_each":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				adt := r.(ADTVal)
				if adt.Variant != "Ok" {
					return adt, nil
				}
			}
			return okVal(NilVal{}), nil
		case "fold":
			xs, acc, cb := args[0].(ListVal).Elements, args[1], args[2].(ClosureVal)
			for _, el := range xs {
				var err error
				acc, err = cb.CallFn([]Value{acc, el})
				if err != nil {
					return nil, err
				}
			}
			return acc, nil
		case "fold_right":
			xs, acc, cb := args[0].(ListVal).Elements, args[1], args[2].(ClosureVal)
			for i := len(xs) - 1; i >= 0; i-- {
				var err error
				acc, err = cb.CallFn([]Value{acc, xs[i]})
				if err != nil {
					return nil, err
				}
			}
			return acc, nil
		case "each":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			for _, el := range xs {
				if _, err := cb.CallFn([]Value{el}); err != nil {
					return nil, err
				}
			}
			return NilVal{}, nil
		case "length":
			return IntVal{V: int64(len(args[0].(ListVal).Elements))}, nil
		case "count":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			var cnt int64
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if b, ok := r.(BoolVal); ok && b.V {
					cnt++
				}
			}
			return IntVal{V: cnt}, nil
		case "reverse":
			xs := args[0].(ListVal).Elements
			out := make([]Value, len(xs))
			for i := range xs {
				out[len(xs)-1-i] = xs[i]
			}
			return ListVal{Elements: out}, nil
		case "prepend":
			xs := args[0].(ListVal).Elements
			out := make([]Value, 0, len(xs)+1)
			out = append(out, args[1])
			out = append(out, xs...)
			return ListVal{Elements: out}, nil
		case "append":
			a, b := args[0].(ListVal).Elements, args[1].(ListVal).Elements
			out := make([]Value, 0, len(a)+len(b))
			out = append(out, a...)
			out = append(out, b...)
			return ListVal{Elements: out}, nil
		case "flatten", "concat":
			var out []Value
			for _, sub := range args[0].(ListVal).Elements {
				out = append(out, sub.(ListVal).Elements...)
			}
			return ListVal{Elements: out}, nil
		case "first":
			xs := args[0].(ListVal).Elements
			if len(xs) == 0 {
				return errNil(), nil
			}
			return okVal(xs[0]), nil
		case "last":
			xs := args[0].(ListVal).Elements
			if len(xs) == 0 {
				return errNil(), nil
			}
			return okVal(xs[len(xs)-1]), nil
		case "rest":
			xs := args[0].(ListVal).Elements
			if len(xs) == 0 {
				return errNil(), nil
			}
			return okVal(ListVal{Elements: xs[1:]}), nil
		case "find":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if b, ok := r.(BoolVal); ok && b.V {
					return okVal(el), nil
				}
			}
			return errNil(), nil
		case "contains":
			for _, el := range args[0].(ListVal).Elements {
				if valuesEqual(el, args[1]) {
					return BoolVal{V: true}, nil
				}
			}
			return BoolVal{V: false}, nil
		case "range":
			from, to := args[0].(IntVal).V, args[1].(IntVal).V
			var out []Value
			step := int64(1)
			if from > to {
				step = -1
			}
			for i := from; ; i += step {
				out = append(out, IntVal{V: i})
				if i == to {
					break
				}
			}
			return ListVal{Elements: out}, nil
		case "repeat":
			n := int(args[1].(IntVal).V)
			var out []Value
			for i := 0; i < n; i++ {
				out = append(out, args[0])
			}
			return ListVal{Elements: out}, nil
		case "wrap":
			return ListVal{Elements: []Value{args[0]}}, nil
		case "take":
			xs := args[0].(ListVal).Elements
			n := int(args[1].(IntVal).V)
			if n < 0 {
				n = 0
			}
			if n > len(xs) {
				n = len(xs)
			}
			return ListVal{Elements: xs[:n]}, nil
		case "drop":
			xs := args[0].(ListVal).Elements
			n := int(args[1].(IntVal).V)
			if n < 0 {
				n = 0
			}
			if n > len(xs) {
				n = len(xs)
			}
			return ListVal{Elements: xs[n:]}, nil
		case "partition":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			var trues, falses []Value
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if r.(BoolVal).V {
					trues = append(trues, el)
				} else {
					falses = append(falses, el)
				}
			}
			return TupleVal{Elements: []Value{ListVal{Elements: trues}, ListVal{Elements: falses}}}, nil
		case "unique":
			xs := args[0].(ListVal).Elements
			var out []Value
			for _, el := range xs {
				dup := false
				for _, prev := range out {
					if valuesEqual(prev, el) {
						dup = true
						break
					}
				}
				if !dup {
					out = append(out, el)
				}
			}
			return ListVal{Elements: out}, nil
		case "intersperse":
			xs := args[0].(ListVal).Elements
			var out []Value
			for i, el := range xs {
				if i > 0 {
					out = append(out, args[1])
				}
				out = append(out, el)
			}
			return ListVal{Elements: out}, nil
		case "zip":
			a, b := args[0].(ListVal).Elements, args[1].(ListVal).Elements
			n := len(a)
			if len(b) < n {
				n = len(b)
			}
			var out []Value
			for i := 0; i < n; i++ {
				out = append(out, TupleVal{Elements: []Value{a[i], b[i]}})
			}
			return ListVal{Elements: out}, nil
		case "unzip":
			var lefts, rights []Value
			for _, el := range args[0].(ListVal).Elements {
				tup := el.(TupleVal).Elements
				lefts = append(lefts, tup[0])
				rights = append(rights, tup[1])
			}
			return TupleVal{Elements: []Value{ListVal{Elements: lefts}, ListVal{Elements: rights}}}, nil
		case "key_find":
			for _, el := range args[0].(ListVal).Elements {
				tup := el.(TupleVal).Elements
				if valuesEqual(tup[0], args[1]) {
					return okVal(tup[1]), nil
				}
			}
			return errNil(), nil
		case "index_map":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			var out []Value
			for idx, el := range xs {
				r, err := cb.CallFn([]Value{el, IntVal{V: int64(idx)}})
				if err != nil {
					return nil, err
				}
				out = append(out, r)
			}
			return ListVal{Elements: out}, nil
		case "any":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if r.(BoolVal).V {
					return BoolVal{V: true}, nil
				}
			}
			return BoolVal{V: false}, nil
		case "all":
			xs, cb := args[0].(ListVal).Elements, args[1].(ClosureVal)
			for _, el := range xs {
				r, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if !r.(BoolVal).V {
					return BoolVal{V: false}, nil
				}
			}
			return BoolVal{V: true}, nil
		}

	case "gleam/result":
		r := args[0].(ADTVal)
		switch fn {
		case "map":
			if r.Variant == "Ok" {
				v, err := args[1].(ClosureVal).CallFn([]Value{r.Fields[0]})
				if err != nil {
					return nil, err
				}
				return okVal(v), nil
			}
			return r, nil
		case "map_error":
			if r.Variant == "Error" {
				v, err := args[1].(ClosureVal).CallFn([]Value{r.Fields[0]})
				if err != nil {
					return nil, err
				}
				return ADTVal{TypeName: "Result", Variant: "Error", Fields: []Value{v}}, nil
			}
			return r, nil
		case "try", "then":
			if r.Variant == "Ok" {
				return args[1].(ClosureVal).CallFn([]Value{r.Fields[0]})
			}
			return r, nil
		case "flatten":
			if r.Variant == "Ok" {
				return r.Fields[0], nil
			}
			return r, nil
		case "or":
			if r.Variant == "Ok" {
				return r, nil
			}
			return args[1], nil
		case "lazy_or":
			if r.Variant == "Ok" {
				return r, nil
			}
			return args[1].(ClosureVal).CallFn(nil)
		case "unwrap":
			if r.Variant == "Ok" {
				return r.Fields[0], nil
			}
			return args[1], nil
		case "lazy_unwrap":
			if r.Variant == "Ok" {
				return r.Fields[0], nil
			}
			return args[1].(ClosureVal).CallFn(nil)
		case "unwrap_error":
			if r.Variant == "Error" {
				return r.Fields[0], nil
			}
			return args[1], nil
		case "unwrap_both":
			return r.Fields[0], nil
		case "nil_error":
			if r.Variant == "Error" {
				return errNil(), nil
			}
			return r, nil
		case "replace":
			if r.Variant == "Ok" {
				return okVal(args[1]), nil
			}
			return r, nil
		case "replace_error":
			if r.Variant == "Error" {
				return ADTVal{TypeName: "Result", Variant: "Error", Fields: []Value{args[1]}}, nil
			}
			return r, nil
		case "is_ok":
			return BoolVal{V: r.Variant == "Ok"}, nil
		case "is_error":
			return BoolVal{V: r.Variant == "Error"}, nil
		}

	case "gleam/option":
		o := args[0].(ADTVal)
		switch fn {
		case "unwrap":
			if o.Variant == "Some" {
				return o.Fields[0], nil
			}
			return args[1], nil
		case "lazy_unwrap":
			if o.Variant == "Some" {
				return o.Fields[0], nil
			}
			return args[1].(ClosureVal).CallFn(nil)
		case "map":
			if o.Variant == "Some" {
				v, err := args[1].(ClosureVal).CallFn([]Value{o.Fields[0]})
				if err != nil {
					return nil, err
				}
				return someVal(v), nil
			}
			return noneVal(), nil
		case "then":
			if o.Variant == "Some" {
				return args[1].(ClosureVal).CallFn([]Value{o.Fields[0]})
			}
			return noneVal(), nil
		case "flatten":
			if o.Variant == "Some" {
				return o.Fields[0], nil
			}
			return noneVal(), nil
		case "or":
			if o.Variant == "Some" {
				return o, nil
			}
			return args[1], nil
		case "lazy_or":
			if o.Variant == "Some" {
				return o, nil
			}
			return args[1].(ClosureVal).CallFn(nil)
		case "is_some":
			return BoolVal{V: o.Variant == "Some"}, nil
		case "is_none":
			return BoolVal{V: o.Variant == "None"}, nil
		case "to_result":
			if o.Variant == "Some" {
				return okVal(o.Fields[0]), nil
			}
			return ADTVal{TypeName: "Result", Variant: "Error", Fields: []Value{args[1]}}, nil
		case "from_result":
			if o.Variant == "Ok" {
				return someVal(o.Fields[0]), nil
			}
			return noneVal(), nil
		}

	case "gleam/bool":
		switch fn {
		case "to_string":
			return StringVal{V: args[0].Inspect()}, nil
		case "to_int":
			if args[0].(BoolVal).V {
				return IntVal{V: 1}, nil
			}
			return IntVal{V: 0}, nil
		case "negate":
			return BoolVal{V: !args[0].(BoolVal).V}, nil
		case "and":
			return BoolVal{V: args[0].(BoolVal).V && args[1].(BoolVal).V}, nil
		case "or":
			return BoolVal{V: args[0].(BoolVal).V || args[1].(BoolVal).V}, nil
		case "guard":
			if args[0].(BoolVal).V {
				return args[1], nil
			}
			return args[2].(ClosureVal).CallFn(nil)
		case "lazy_guard":
			if args[0].(BoolVal).V {
				return args[1].(ClosureVal).CallFn(nil)
			}
			return args[2].(ClosureVal).CallFn(nil)
		}

	case "gleam/pair":
		switch fn {
		case "new":
			return TupleVal{Elements: []Value{args[0], args[1]}}, nil
		case "first":
			return args[0].(TupleVal).Elements[0], nil
		case "second":
			return args[0].(TupleVal).Elements[1], nil
		case "swap":
			t := args[0].(TupleVal).Elements
			return TupleVal{Elements: []Value{t[1], t[0]}}, nil
		case "map_first":
			t := args[0].(TupleVal).Elements
			v, err := args[1].(ClosureVal).CallFn([]Value{t[0]})
			if err != nil {
				return nil, err
			}
			return TupleVal{Elements: []Value{v, t[1]}}, nil
		case "map_second":
			t := args[0].(TupleVal).Elements
			v, err := args[1].(ClosureVal).CallFn([]Value{t[1]})
			if err != nil {
				return nil, err
			}
			return TupleVal{Elements: []Value{t[0], v}}, nil
		}

	case "gleam/function":
		switch fn {
		case "identity":
			return args[0], nil
		case "tap":
			_, err := args[1].(ClosureVal).CallFn([]Value{args[0]})
			if err != nil {
				return nil, err
			}
			return args[0], nil
		}

	case "gleam/dict":
		switch fn {
		case "new":
			return DictVal{Entries: map[string][2]Value{}}, nil
		case "is_empty":
			return BoolVal{V: len(args[0].(DictVal).Entries) == 0}, nil
		case "has_key":
			_, exists := args[0].(DictVal).Entries[args[1].Inspect()]
			return BoolVal{V: exists}, nil
		case "from_list":
			m := map[string][2]Value{}
			for _, el := range args[0].(ListVal).Elements {
				tup := el.(TupleVal).Elements
				m[tup[0].Inspect()] = [2]Value{tup[0], tup[1]}
			}
			return DictVal{Entries: m}, nil
		case "to_list":
			d := args[0].(DictVal)
			var els []Value
			for _, pair := range d.Entries {
				els = append(els, TupleVal{Elements: []Value{pair[0], pair[1]}})
			}
			return ListVal{Elements: els}, nil
		case "insert":
			d := args[0].(DictVal)
			cp := map[string][2]Value{}
			for k, v := range d.Entries {
				cp[k] = v
			}
			cp[args[1].Inspect()] = [2]Value{args[1], args[2]}
			return DictVal{Entries: cp}, nil
		case "get":
			d := args[0].(DictVal)
			if pair, ok := d.Entries[args[1].Inspect()]; ok {
				return okVal(pair[1]), nil
			}
			return errNil(), nil
		case "delete":
			d := args[0].(DictVal)
			cp := map[string][2]Value{}
			target := args[1].Inspect()
			for k, v := range d.Entries {
				if k != target {
					cp[k] = v
				}
			}
			return DictVal{Entries: cp}, nil
		case "filter":
			d, cb := args[0].(DictVal), args[1].(ClosureVal)
			cp := map[string][2]Value{}
			for k, pair := range d.Entries {
				r, err := cb.CallFn([]Value{pair[0], pair[1]})
				if err != nil {
					return nil, err
				}
				if b, ok := r.(BoolVal); ok && b.V {
					cp[k] = pair
				}
			}
			return DictVal{Entries: cp}, nil
		case "map_values":
			d, cb := args[0].(DictVal), args[1].(ClosureVal)
			cp := map[string][2]Value{}
			for k, pair := range d.Entries {
				r, err := cb.CallFn([]Value{pair[0], pair[1]})
				if err != nil {
					return nil, err
				}
				cp[k] = [2]Value{pair[0], r}
			}
			return DictVal{Entries: cp}, nil
		case "merge":
			d1, d2 := args[0].(DictVal), args[1].(DictVal)
			cp := map[string][2]Value{}
			for k, v := range d1.Entries {
				cp[k] = v
			}
			for k, v := range d2.Entries {
				cp[k] = v
			}
			return DictVal{Entries: cp}, nil
		case "take":
			d := args[0].(DictVal)
			cp := map[string][2]Value{}
			for _, keyVal := range args[1].(ListVal).Elements {
				k := keyVal.Inspect()
				if pair, ok := d.Entries[k]; ok {
					cp[k] = pair
				}
			}
			return DictVal{Entries: cp}, nil
		case "drop":
			d := args[0].(DictVal)
			dropSet := map[string]bool{}
			for _, keyVal := range args[1].(ListVal).Elements {
				dropSet[keyVal.Inspect()] = true
			}
			cp := map[string][2]Value{}
			for k, pair := range d.Entries {
				if !dropSet[k] {
					cp[k] = pair
				}
			}
			return DictVal{Entries: cp}, nil
		case "fold":
			d, acc, cb := args[0].(DictVal), args[1], args[2].(ClosureVal)
			for _, pair := range d.Entries {
				var err error
				acc, err = cb.CallFn([]Value{acc, pair[0], pair[1]})
				if err != nil {
					return nil, err
				}
			}
			return acc, nil
		case "each":
			d, cb := args[0].(DictVal), args[1].(ClosureVal)
			for _, pair := range d.Entries {
				if _, err := cb.CallFn([]Value{pair[0], pair[1]}); err != nil {
					return nil, err
				}
			}
			return NilVal{}, nil
		case "size":
			return IntVal{V: int64(len(args[0].(DictVal).Entries))}, nil
		case "keys":
			var ks []Value
			for _, pair := range args[0].(DictVal).Entries {
				ks = append(ks, pair[0])
			}
			return ListVal{Elements: ks}, nil
		case "values":
			var vs []Value
			for _, pair := range args[0].(DictVal).Entries {
				vs = append(vs, pair[1])
			}
			return ListVal{Elements: vs}, nil
		}

	// BEAM-only lightweight process concurrency (`gleam/erlang/process`)!
	case "gleam/erlang/process":
		switch fn {
		case "self":
			return PidVal{ID: pid}, nil
		case "pid_to_string":
			return StringVal{V: args[0].(PidVal).ID}, nil
		case "new_subject":
			id := int(atomic.AddInt64(&vm.subjSeq, 1))
			subj := SubjectVal{
				ID:       id,
				OwnerPID: pid,
				Ch:       make(chan Value, 128),
			}
			vm.mu.Lock()
			if p, ok := vm.processes[pid]; ok {
				p.subjects = append(p.subjects, &subj)
			}
			vm.mu.Unlock()
			return subj, nil
		case "send":
			subj := args[0].(SubjectVal)
			msg := args[1]
			vm.mu.Lock()
			if sender, ok := vm.processes[pid]; ok {
				sender.msgSent++
				sender.lastMsg = "sent " + msg.Inspect()
			}
			vm.mu.Unlock()
			subj.Ch <- msg
			return NilVal{}, nil
		case "receive":
			subj := args[0].(SubjectVal)
			timeoutMs := args[1].(IntVal).V
			vm.mu.Lock()
			if p, ok := vm.processes[pid]; ok {
				p.status = "WAITING"
			}
			vm.mu.Unlock()
			select {
			case msg := <-subj.Ch:
				vm.mu.Lock()
				if p, ok := vm.processes[pid]; ok {
					p.status = "RUNNING"
					p.msgRecv++
					p.lastMsg = "recv " + msg.Inspect()
				}
				vm.mu.Unlock()
				return okVal(msg), nil
			case <-time.After(time.Duration(timeoutMs) * time.Millisecond):
				vm.mu.Lock()
				if p, ok := vm.processes[pid]; ok {
					p.status = "RUNNING"
				}
				vm.mu.Unlock()
				return errNil(), nil
			}
		case "start":
			cb := args[0].(ClosureVal)
			linked := true
			if len(args) > 1 {
				if b, ok := args[1].(BoolVal); ok {
					linked = b.V
				}
			}
			childPID := vm.spawnProcRecord("spawned:"+cb.Name, linked)
			go func() {
				_, err := cb.CallFn(nil)
				vm.mu.Lock()
				if p, ok := vm.processes[childPID]; ok {
					if err != nil {
						p.status = "CRASHED"
					} else {
						p.status = "COMPLETED"
					}
				}
				vm.mu.Unlock()
			}()
			return PidVal{ID: childPID}, nil
		case "sleep":
			ms := args[0].(IntVal).V
			if ms > 0 && ms <= 5000 {
				time.Sleep(time.Duration(ms) * time.Millisecond)
			}
			return NilVal{}, nil
		}

	case "gleam/yielder":
		switch fn {
		case "from_list":
			return args[0], nil
		case "to_list":
			return args[0], nil
		case "empty":
			return ListVal{}, nil
		case "single":
			return ListVal{Elements: []Value{args[0]}}, nil
		case "range":
			from, to := args[0].(IntVal).V, args[1].(IntVal).V
			var els []Value
			step := int64(1)
			if from > to {
				step = -1
			}
			for cur := from; ; cur += step {
				els = append(els, IntVal{V: cur})
				if cur == to {
					break
				}
			}
			return ListVal{Elements: els}, nil
		case "map":
			lv := args[0].(ListVal)
			cb := args[1].(ClosureVal)
			var out []Value
			for _, el := range lv.Elements {
				mv, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				out = append(out, mv)
			}
			return ListVal{Elements: out}, nil
		case "filter":
			lv := args[0].(ListVal)
			cb := args[1].(ClosureVal)
			var out []Value
			for _, el := range lv.Elements {
				keep, err := cb.CallFn([]Value{el})
				if err != nil {
					return nil, err
				}
				if b, ok := keep.(BoolVal); ok && b.V {
					out = append(out, el)
				}
			}
			return ListVal{Elements: out}, nil
		case "take":
			lv := args[0].(ListVal)
			n := int(args[1].(IntVal).V)
			if n <= 0 {
				return ListVal{}, nil
			}
			if n > len(lv.Elements) {
				n = len(lv.Elements)
			}
			return ListVal{Elements: lv.Elements[:n]}, nil
		case "drop":
			lv := args[0].(ListVal)
			n := int(args[1].(IntVal).V)
			if n <= 0 {
				return lv, nil
			}
			if n >= len(lv.Elements) {
				return ListVal{}, nil
			}
			return ListVal{Elements: lv.Elements[n:]}, nil
		case "fold":
			lv := args[0].(ListVal)
			acc := args[1]
			cb := args[2].(ClosureVal)
			var err error
			for _, el := range lv.Elements {
				acc, err = cb.CallFn([]Value{acc, el})
				if err != nil {
					return nil, err
				}
			}
			return acc, nil
		case "length":
			return IntVal{V: int64(len(args[0].(ListVal).Elements))}, nil
		case "first":
			lv := args[0].(ListVal)
			if len(lv.Elements) == 0 {
				return errNil(), nil
			}
			return okVal(lv.Elements[0]), nil
		}

	case "gleam/dynamic/decode":
		switch fn {
		case "success":
			return ADTVal{TypeName: "Decoder", Variant: "Decoder", Fields: []Value{args[0]}}, nil
		case "failure":
			return ADTVal{TypeName: "Decoder", Variant: "DecoderFailure", Fields: args}, nil
		case "field", "subfield":
			if len(args) >= 3 {
				if cb, ok := args[2].(ClosureVal); ok {
					return cb.CallFn([]Value{NilVal{}})
				}
			}
			return ADTVal{TypeName: "Decoder", Variant: "Decoder"}, nil
		case "optional_field":
			if len(args) >= 4 {
				if cb, ok := args[3].(ClosureVal); ok {
					return cb.CallFn([]Value{args[1]})
				}
			}
			return ADTVal{TypeName: "Decoder", Variant: "Decoder"}, nil
		case "map", "then", "list", "optional", "at", "optionally_at", "one_of", "collapse_errors", "into":
			return ADTVal{TypeName: "Decoder", Variant: "Decoder"}, nil
		case "run":
			if len(args) >= 2 {
				if dec, ok := args[1].(ADTVal); ok && len(dec.Fields) > 0 {
					return okVal(dec.Fields[0]), nil
				}
			}
			return okVal(args[0]), nil
		}

	case "gleeunit":
		if fn == "main" {
			return NilVal{}, nil
		}

	case "gleeunit/should":
		switch fn {
		case "equal":
			if !valuesEqual(args[0], args[1]) {
				return nil, fmt.Errorf("should.equal failed:\n  actual:   %s\n  expected: %s", args[0].Inspect(), args[1].Inspect())
			}
			return NilVal{}, nil
		case "not_equal":
			if valuesEqual(args[0], args[1]) {
				return nil, fmt.Errorf("should.not_equal failed: both equal %s", args[0].Inspect())
			}
			return NilVal{}, nil
		case "be_ok":
			adt, ok := args[0].(ADTVal)
			if !ok || adt.Variant != "Ok" {
				return nil, fmt.Errorf("should.be_ok failed: got %s", args[0].Inspect())
			}
			return adt.Fields[0], nil
		case "be_error":
			adt, ok := args[0].(ADTVal)
			if !ok || adt.Variant != "Error" {
				return nil, fmt.Errorf("should.be_error failed: got %s", args[0].Inspect())
			}
			return adt.Fields[0], nil
		case "be_some":
			adt, ok := args[0].(ADTVal)
			if !ok || adt.Variant != "Some" {
				return nil, fmt.Errorf("should.be_some failed: got %s", args[0].Inspect())
			}
			return adt.Fields[0], nil
		case "be_none":
			adt, ok := args[0].(ADTVal)
			if !ok || adt.Variant != "None" {
				return nil, fmt.Errorf("should.be_none failed: got %s", args[0].Inspect())
			}
			return NilVal{}, nil
		case "be_true":
			b, ok := args[0].(BoolVal)
			if !ok || !b.V {
				return nil, fmt.Errorf("should.be_true failed: got %s", args[0].Inspect())
			}
			return NilVal{}, nil
		case "be_false":
			b, ok := args[0].(BoolVal)
			if !ok || b.V {
				return nil, fmt.Errorf("should.be_false failed: got %s", args[0].Inspect())
			}
			return NilVal{}, nil
		case "fail":
			return nil, fmt.Errorf("should.fail() invoked")
		}
	}

	return nil, fmt.Errorf("unsupported stdlib call %s.%s", modPath, fn)
}

func evalBinaryValues(op string, lv, rv Value) (Value, error) {
	switch op {
	case "==":
		return BoolVal{V: valuesEqual(lv, rv)}, nil
	case "!=":
		return BoolVal{V: !valuesEqual(lv, rv)}, nil
	case "<>":
		return StringVal{V: lv.(StringVal).V + rv.(StringVal).V}, nil
	case "+", "-", "*", "/", "%", "<", "<=", ">", ">=":
		li, ok1 := lv.(IntVal)
		ri, ok2 := rv.(IntVal)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("integer operator '%s' received %s and %s", op, lv.TypeString(), rv.TypeString())
		}
		switch op {
		case "+":
			return IntVal{V: li.V + ri.V}, nil
		case "-":
			return IntVal{V: li.V - ri.V}, nil
		case "*":
			return IntVal{V: li.V * ri.V}, nil
		case "/":
			if ri.V == 0 {
				return IntVal{V: 0}, nil
			}
			return IntVal{V: li.V / ri.V}, nil
		case "%":
			if ri.V == 0 {
				return IntVal{V: 0}, nil
			}
			return IntVal{V: li.V % ri.V}, nil
		case "<":
			return BoolVal{V: li.V < ri.V}, nil
		case "<=":
			return BoolVal{V: li.V <= ri.V}, nil
		case ">":
			return BoolVal{V: li.V > ri.V}, nil
		case ">=":
			return BoolVal{V: li.V >= ri.V}, nil
		}
	case "+.", "-.", "*.", "/.", "%.", "<.", "<=.", ">.", ">=.":
		lf, ok1 := lv.(FloatVal)
		rf, ok2 := rv.(FloatVal)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("float operator '%s' received %s and %s", op, lv.TypeString(), rv.TypeString())
		}
		switch op {
		case "+.":
			return FloatVal{V: lf.V + rf.V}, nil
		case "-.":
			return FloatVal{V: lf.V - rf.V}, nil
		case "*.":
			return FloatVal{V: lf.V * rf.V}, nil
		case "/.":
			if rf.V == 0 {
				return FloatVal{V: 0}, nil
			}
			return FloatVal{V: lf.V / rf.V}, nil
		case "%.":
			if rf.V == 0 {
				return FloatVal{V: 0}, nil
			}
			return FloatVal{V: math.Mod(lf.V, rf.V)}, nil
		case "<.":
			return BoolVal{V: lf.V < rf.V}, nil
		case "<=.":
			return BoolVal{V: lf.V <= rf.V}, nil
		case ">.":
			return BoolVal{V: lf.V > rf.V}, nil
		case ">=.":
			return BoolVal{V: lf.V >= rf.V}, nil
		}
	}
	return nil, fmt.Errorf("unknown binary operator '%s'", op)
}

func matchAndBindPattern(pat Pattern, val Value, env *evalEnv) bool {
	return matchAndBindPatternWithMod(pat, val, env, nil)
}

func matchAndBindPatternWithMod(pat Pattern, val Value, env *evalEnv, mod *Module) bool {
	if pat.Alias != "" {
		env.set(pat.Alias, val)
	}
	switch pat.Kind {
	case "wildcard":
		return true
	case "var":
		env.set(pat.Name, val)
		return true
	case "int":
		iv, ok := val.(IntVal)
		return ok && iv.V == pat.IntVal
	case "float":
		fv, ok := val.(FloatVal)
		return ok && fv.V == pat.FloatVal
	case "bool":
		bv, ok := val.(BoolVal)
		return ok && bv.V == pat.BoolVal
	case "nil":
		_, ok := val.(NilVal)
		return ok
	case "string":
		sv, ok := val.(StringVal)
		return ok && sv.V == pat.Literal
	case "concat":
		sv, ok := val.(StringVal)
		if !ok {
			return false
		}
		prefixStr := pat.Prefix
		if pat.PrefixVar != "" {
			resolved := false
			if v, exists := env.get(pat.PrefixVar); exists {
				if psv, isStr := v.(StringVal); isStr {
					prefixStr = psv.V
					resolved = true
				}
			}
			if !resolved && mod != nil {
				for _, cd := range mod.Consts {
					if cd.Name == pat.PrefixVar {
						if sl, ok := cd.Value.(*StringLit); ok {
							prefixStr = sl.Value
						}
					}
				}
			}
		}
		if !strings.HasPrefix(sv.V, prefixStr) {
			return false
		}
		if pat.PrefixAlias != "" {
			env.set(pat.PrefixAlias, StringVal{V: prefixStr})
		}
		if pat.Tail != nil {
			return matchAndBindPatternWithMod(*pat.Tail, StringVal{V: strings.TrimPrefix(sv.V, prefixStr)}, env, mod)
		}
		return true
	case "bit_array":
		bv, ok := val.(BitArrayVal)
		if !ok {
			return false
		}
		offset := 0
		for _, seg := range pat.BitSegments {
			isBytesSlice := hasBitOpt(seg.Options, "bytes", "binary", "bits", "bit_string")
			isUtf8 := hasBitOpt(seg.Options, "utf8") || seg.Pattern.Kind == "string"
			byteLen := -1
			for _, opt := range seg.Options {
				if n, err := strconv.Atoi(opt.Name); err == nil && n > 0 {
					byteLen = (n + 7) / 8
				} else if opt.Name == "size" && opt.Arg != nil {
					switch a := opt.Arg.(type) {
					case *IntLit:
						if isBytesSlice {
							byteLen = int(a.Value)
						} else {
							byteLen = (int(a.Value) + 7) / 8
						}
					case *VarExpr:
						if lv, exists := env.get(a.Name); exists {
							if iv, isInt := lv.(IntVal); isInt {
								if isBytesSlice {
									byteLen = int(iv.V)
								} else {
									byteLen = (int(iv.V) + 7) / 8
								}
							}
						}
					}
				}
			}
			if isUtf8 && seg.Pattern.Kind == "string" {
				want := []byte(seg.Pattern.Literal)
				if offset+len(want) > len(bv.Bytes) {
					return false
				}
				for i, wb := range want {
					if bv.Bytes[offset+i] != wb {
						return false
					}
				}
				if seg.Pattern.Alias != "" {
					env.set(seg.Pattern.Alias, StringVal{V: seg.Pattern.Literal})
				}
				offset += len(want)
			} else if isBytesSlice {
				if byteLen < 0 {
					// consumes remaining bytes
					sub := BitArrayVal{Bytes: bv.Bytes[offset:]}
					if !matchAndBindPatternWithMod(seg.Pattern, sub, env, mod) {
						return false
					}
					offset = len(bv.Bytes)
				} else {
					if offset+byteLen > len(bv.Bytes) {
						return false
					}
					sub := BitArrayVal{Bytes: bv.Bytes[offset : offset+byteLen]}
					if !matchAndBindPatternWithMod(seg.Pattern, sub, env, mod) {
						return false
					}
					offset += byteLen
				}
			} else {
				if byteLen <= 0 {
					byteLen = 1
				}
				if offset+byteLen > len(bv.Bytes) {
					return false
				}
				var num int64
				isLittle := hasBitOpt(seg.Options, "little")
				for i := 0; i < byteLen; i++ {
					idx := offset + i
					if isLittle {
						num |= int64(bv.Bytes[idx]) << uint(i*8)
					} else {
						num = (num << 8) | int64(bv.Bytes[idx])
					}
				}
				if !matchAndBindPatternWithMod(seg.Pattern, IntVal{V: num}, env, mod) {
					return false
				}
				offset += byteLen
			}
		}
		return offset == len(bv.Bytes)
	case "tuple":
		tv, ok := val.(TupleVal)
		if !ok || len(tv.Elements) != len(pat.Elements) {
			return false
		}
		for i := range pat.Elements {
			if !matchAndBindPattern(pat.Elements[i], tv.Elements[i], env) {
				return false
			}
		}
		return true
	case "list":
		lv, ok := val.(ListVal)
		if !ok {
			return false
		}
		if pat.Tail == nil && len(lv.Elements) != len(pat.Elements) {
			return false
		}
		if pat.Tail != nil && len(lv.Elements) < len(pat.Elements) {
			return false
		}
		for i := range pat.Elements {
			if !matchAndBindPattern(pat.Elements[i], lv.Elements[i], env) {
				return false
			}
		}
		if pat.Tail != nil {
			return matchAndBindPattern(*pat.Tail, ListVal{Elements: lv.Elements[len(pat.Elements):]}, env)
		}
		return true
	case "constructor":
		adt, ok := val.(ADTVal)
		if !ok || adt.Variant != pat.Name {
			return false
		}
		for i, pf := range pat.Fields {
			var fieldVal Value
			found := false
			if pf.Label != "" {
				for li, lbl := range adt.Labels {
					if lbl == pf.Label && li < len(adt.Fields) {
						fieldVal = adt.Fields[li]
						found = true
						break
					}
				}
			}
			if !found {
				if i >= len(adt.Fields) {
					return false
				}
				fieldVal = adt.Fields[i]
			}
			if !matchAndBindPattern(pf.Pattern, fieldVal, env) {
				return false
			}
		}
		return true
	}
	return false
}

// ============================================================================
// Interactive Step Debugger, Test Runner & REPL Support
// ============================================================================

type StackFrame struct {
	Function string `json:"function"`
	Module   string `json:"module"`
	File     string `json:"file"`
	Line     int    `json:"line"`
}

type DebugVar struct {
	Name     string     `json:"name"`
	Value    string     `json:"value"`
	Type     string     `json:"type"`
	Children []DebugVar `json:"children,omitempty"`
}

func valueToDebugVar(name string, v Value) DebugVar {
	if v == nil {
		return DebugVar{Name: name, Value: "Nil", Type: "Nil"}
	}
	dv := DebugVar{Name: name, Value: v.Inspect(), Type: v.TypeString()}
	switch x := v.(type) {
	case ADTVal:
		for i, f := range x.Fields {
			lbl := fmt.Sprintf("[%d]", i)
			if i < len(x.Labels) && x.Labels[i] != "" {
				lbl = x.Labels[i]
			}
			dv.Children = append(dv.Children, valueToDebugVar(lbl, f))
		}
	case ListVal:
		limit := len(x.Elements)
		if limit > 25 {
			limit = 25
		}
		for i := 0; i < limit; i++ {
			dv.Children = append(dv.Children, valueToDebugVar(fmt.Sprintf("[%d]", i), x.Elements[i]))
		}
	case TupleVal:
		for i, el := range x.Elements {
			dv.Children = append(dv.Children, valueToDebugVar(fmt.Sprintf(".%d", i), el))
		}
	}
	return dv
}

type DebugAction string

const (
	DebugContinue DebugAction = "continue"
	DebugStepOver DebugAction = "step_over"
	DebugStepInto DebugAction = "step_into"
	DebugStepOut  DebugAction = "step_out"
	DebugStop     DebugAction = "stop"
)

type DebugState struct {
	SessionID     string                `json:"sessionId"`
	Status        string                `json:"status"` // "paused", "completed", "error"
	Target        TargetMode            `json:"target"`
	File          string                `json:"file"`
	Line          int                   `json:"line"`
	CallStack     []StackFrame          `json:"callStack"`
	Variables     []DebugVar            `json:"variables"`
	Stdout        string                `json:"stdout"`
	Error         string                `json:"error,omitempty"`
	ReturnValue   string                `json:"returnValue,omitempty"`
	BeamProcesses []BeamProcessSnapshot `json:"beamProcesses,omitempty"`
}

type DebugController struct {
	SessionID   string
	mu          sync.Mutex
	breakpoints map[string]map[int]bool
	stack       []StackFrame
	mode        DebugAction
	stepDepth   int
	cmdCh       chan DebugAction
	stateCh     chan DebugState
	pausedEnv   *evalEnv
	pausedMod   *Module
	pausedVM    *BeamVM
	stopped     bool
}

func NewDebugController(sessionID string, breakpoints map[string][]int, stopOnEntry bool) *DebugController {
	bpMap := map[string]map[int]bool{}
	for file, lines := range breakpoints {
		norm := strings.ReplaceAll(file, "\\", "/")
		bpMap[norm] = map[int]bool{}
		for _, ln := range lines {
			bpMap[norm][ln] = true
		}
	}
	initialMode := DebugContinue
	if stopOnEntry {
		initialMode = DebugStepInto
	}
	return &DebugController{
		SessionID:   sessionID,
		breakpoints: bpMap,
		mode:        initialMode,
		cmdCh:       make(chan DebugAction, 1),
		stateCh:     make(chan DebugState, 1),
	}
}

func (dc *DebugController) UpdateBreakpoints(breakpoints map[string][]int) {
	dc.mu.Lock()
	defer dc.mu.Unlock()
	bpMap := map[string]map[int]bool{}
	for file, lines := range breakpoints {
		norm := strings.ReplaceAll(file, "\\", "/")
		bpMap[norm] = map[int]bool{}
		for _, ln := range lines {
			bpMap[norm][ln] = true
		}
	}
	dc.breakpoints = bpMap
}

func (dc *DebugController) pushFrame(f StackFrame) {
	dc.mu.Lock()
	dc.stack = append(dc.stack, f)
	dc.mu.Unlock()
}

func (dc *DebugController) popFrame() {
	dc.mu.Lock()
	if len(dc.stack) > 0 {
		dc.stack = dc.stack[:len(dc.stack)-1]
	}
	dc.mu.Unlock()
}

func (dc *DebugController) onStatement(vm *BeamVM, file string, line int, env *evalEnv) error {
	dc.mu.Lock()
	if dc.stopped {
		dc.mu.Unlock()
		return fmt.Errorf("debug session terminated by user")
	}
	depth := len(dc.stack)
	if depth > 0 {
		dc.stack[depth-1].File = file
		dc.stack[depth-1].Line = line
	}
	hasBP := false
	if lines, ok := dc.breakpoints[file]; ok && lines[line] {
		hasBP = true
	}

	shouldPause := hasBP
	switch dc.mode {
	case DebugStepInto:
		shouldPause = true
	case DebugStepOver:
		if depth <= dc.stepDepth {
			shouldPause = true
		}
	case DebugStepOut:
		if depth < dc.stepDepth {
			shouldPause = true
		}
	}

	if !shouldPause {
		dc.mu.Unlock()
		return nil
	}

	// Build reversed call stack (top frame = current execution point)
	stackSnap := make([]StackFrame, len(dc.stack))
	for i := range dc.stack {
		stackSnap[len(dc.stack)-1-i] = dc.stack[i]
	}
	dc.pausedEnv = env
	dc.pausedVM = vm
	if modName, ok := vm.pa.FileToMod[file]; ok {
		dc.pausedMod = vm.pa.Modules[modName]
	}
	vm.mu.Lock()
	outSnap := vm.stdout.String()
	vm.mu.Unlock()
	dc.mu.Unlock()

	dc.stateCh <- DebugState{
		SessionID:     dc.SessionID,
		Status:        "paused",
		Target:        vm.target,
		File:          file,
		Line:          line,
		CallStack:     stackSnap,
		Variables:     env.flatten(),
		Stdout:        outSnap,
		BeamProcesses: vm.snapshotProcesses(),
	}

	action := <-dc.cmdCh
	dc.mu.Lock()
	defer dc.mu.Unlock()
	if action == DebugStop {
		dc.stopped = true
		return fmt.Errorf("debug session stopped")
	}
	dc.mode = action
	dc.stepDepth = depth
	return nil
}

// StartDebugSession launches a background debuggable execution and returns the initial DebugState.
func StartDebugSession(pa *ProjectAnalysis, target TargetMode, entryMod, entryFn string, breakpoints map[string][]int, stopOnEntry bool) (*DebugController, DebugState) {
	sessionID := fmt.Sprintf("dbg-%d", time.Now().UnixNano())
	dc := NewDebugController(sessionID, breakpoints, stopOnEntry)
	vm := NewBeamVM(pa, target)
	vm.debugHook = dc

	go func() {
		res := vm.RunFunction(entryMod, entryFn)
		status := "completed"
		errStr := ""
		if !res.Success {
			status = "error"
			errStr = res.Stderr
		}
		dc.stateCh <- DebugState{
			SessionID:     sessionID,
			Status:        status,
			Target:        target,
			Stdout:        res.Stdout,
			Error:         errStr,
			ReturnValue:   res.ReturnValue,
			BeamProcesses: res.BeamProcesses,
		}
	}()

	state := <-dc.stateCh
	return dc, state
}

func (dc *DebugController) Step(action DebugAction) DebugState {
	dc.cmdCh <- action
	return <-dc.stateCh
}

// EvalInPausedFrame evaluates a Watch / Debug Console Gleam expression in the currently paused stack frame!
func (dc *DebugController) EvalInPausedFrame(exprSrc string) (string, string, error) {
	dc.mu.Lock()
	env := dc.pausedEnv
	mod := dc.pausedMod
	vm := dc.pausedVM
	dc.mu.Unlock()
	if env == nil || mod == nil || vm == nil {
		return "", "", fmt.Errorf("debugger is not currently paused at a stack frame")
	}
	wrapped := "pub fn gleam_watch_eval() {\n  " + exprSrc + "\n}\n"
	tmpMod, diags := ParseModule("gleam_watch", "gleam_watch.gleam", wrapped)
	for _, d := range diags {
		if d.Severity == SeverityError {
			return "", "", fmt.Errorf("syntax error: %s", d.Message)
		}
	}
	if len(tmpMod.Functions) == 0 || tmpMod.Functions[0].Body == nil {
		return "", "", fmt.Errorf("invalid expression")
	}
	// Temporarily detach debugHook so Watch evaluation does not recursively pause!
	origHook := vm.debugHook
	vm.debugHook = nil
	defer func() { vm.debugHook = origHook }()

	watchEnv := newEvalEnv(env)
	val, err := vm.evalBlockStmts("<0.watch.0>", mod, tmpMod.Functions[0].Body.Stmts, watchEnv)
	if err != nil {
		return "", "", err
	}
	return val.Inspect(), val.TypeString(), nil
}

// ============================================================================
// Test Runner (gleeunit compatible!)
// ============================================================================

type TestCaseResult struct {
	Module     string  `json:"module"`
	File       string  `json:"file"`
	Name       string  `json:"name"`
	Line       int     `json:"line"`
	Passed     bool    `json:"passed"`
	DurationMs float64 `json:"durationMs"`
	Error      string  `json:"error,omitempty"`
	Stdout     string  `json:"stdout,omitempty"`
}

type TestSuiteResult struct {
	Target     TargetMode       `json:"target"`
	Engine     string           `json:"engine"`
	Total      int              `json:"total"`
	Passed     int              `json:"passed"`
	Failed     int              `json:"failed"`
	DurationMs float64          `json:"durationMs"`
	Tests      []TestCaseResult `json:"tests"`
}

// DiscoverTests lists all public `*_test()` functions across the analyzed project.
func DiscoverTests(pa *ProjectAnalysis) []TestCaseResult {
	var tests []TestCaseResult
	var modNames []string
	for m := range pa.Modules {
		modNames = append(modNames, m)
	}
	sort.Strings(modNames)
	for _, m := range modNames {
		mod := pa.Modules[m]
		for _, fd := range mod.Functions {
			if fd.Public && strings.HasSuffix(fd.Name, "_test") && len(fd.Params) == 0 {
				tests = append(tests, TestCaseResult{
					Module: mod.Name,
					File:   mod.File,
					Name:   fd.Name,
					Line:   fd.NameSpan.Start.Line,
				})
			}
		}
	}
	return tests
}

// RunTestsInVM runs discovered test cases (optionally filtered by filterSubstr) on the Go Gleam/BEAM VM.
func RunTestsInVM(pa *ProjectAnalysis, target TargetMode, filter string) TestSuiteResult {
	start := time.Now()
	discovered := DiscoverTests(pa)
	suite := TestSuiteResult{
		Target: target,
		Engine: "Gleam Studio Native Test Runner (" + string(target) + ")",
	}
	for _, tc := range discovered {
		fullName := tc.Module + "." + tc.Name
		if filter != "" && !strings.Contains(fullName, filter) && !strings.Contains(tc.File, filter) {
			continue
		}
		vm := NewBeamVM(pa, target)
		res := vm.RunFunction(tc.Module, tc.Name)
		tc.Passed = res.Success
		tc.DurationMs = res.DurationMs
		tc.Stdout = res.Stdout
		if !res.Success {
			tc.Error = res.Stderr
			suite.Failed++
		} else {
			suite.Passed++
		}
		suite.Total++
		suite.Tests = append(suite.Tests, tc)
	}
	suite.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
	return suite
}

// ============================================================================
// Interactive Gleam REPL Session
// ============================================================================

type REPLResult struct {
	Value           string     `json:"value"`
	Type            string     `json:"type"`
	Stdout          string     `json:"stdout,omitempty"`
	Error           string     `json:"error,omitempty"`
	Target          TargetMode `json:"target"`
	CompiledPreview string     `json:"compiledPreview,omitempty"`
}

type REPLSession struct {
	mu      sync.Mutex
	imports []string
	decls   []string
	lets    []string
}

func NewREPLSession() *REPLSession {
	return &REPLSession{
		imports: []string{
			"import gleam/io",
			"import gleam/int",
			"import gleam/float",
			"import gleam/string",
			"import gleam/list",
			"import gleam/result",
			"import gleam/option.{Some, None}",
			"import gleam/dict",
		},
	}
}

func (rs *REPLSession) Reset() {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.decls = nil
	rs.lets = nil
}

func (rs *REPLSession) Eval(input string, baseFiles map[string]string, target TargetMode) REPLResult {
	rs.mu.Lock()
	defer rs.mu.Unlock()

	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return REPLResult{Value: "Nil", Type: "Nil", Target: target}
	}
	if trimmed == ":reset" || trimmed == ":clear" {
		rs.decls = nil
		rs.lets = nil
		return REPLResult{Value: "\"REPL session reset\"", Type: "String", Target: target}
	}

	isImport := strings.HasPrefix(trimmed, "import ")
	isDecl := strings.HasPrefix(trimmed, "pub fn ") || strings.HasPrefix(trimmed, "fn ") && strings.Contains(trimmed, ") {") && !strings.HasPrefix(trimmed, "fn(") ||
		strings.HasPrefix(trimmed, "pub type ") || strings.HasPrefix(trimmed, "type ") ||
		strings.HasPrefix(trimmed, "pub const ") || strings.HasPrefix(trimmed, "const ")
	isLet := strings.HasPrefix(trimmed, "let ")

	var sb strings.Builder
	for _, imp := range rs.imports {
		sb.WriteString(imp + "\n")
	}
	if target == TargetBeam {
		sb.WriteString("import gleam/erlang/process\n")
	}
	if isImport {
		sb.WriteString(trimmed + "\n")
	}
	sb.WriteByte('\n')
	for _, d := range rs.decls {
		sb.WriteString(d + "\n\n")
	}
	if isDecl {
		sb.WriteString(trimmed + "\n\n")
	}
	sb.WriteString("pub fn gleam_repl_eval() {\n")
	for _, l := range rs.lets {
		sb.WriteString("  " + l + "\n")
	}
	if isLet {
		sb.WriteString("  " + trimmed + "\n")
	} else if !isImport && !isDecl {
		sb.WriteString("  " + trimmed + "\n")
	} else {
		sb.WriteString("  Nil\n")
	}
	sb.WriteString("}\n")

	files := map[string]string{}
	for k, v := range baseFiles {
		files[k] = v
	}
	files["src/gleam_repl_eval.gleam"] = sb.String()

	pa := AnalyzeWorkspace(files, nil, target)
	for _, d := range pa.Diagnostics["src/gleam_repl_eval.gleam"] {
		if d.Severity == SeverityError {
			return REPLResult{Error: d.Message, Target: target}
		}
	}

	vm := NewBeamVM(pa, target)
	execRes := vm.RunFunction("gleam_repl_eval", "gleam_repl_eval")
	if !execRes.Success {
		return REPLResult{Error: execRes.Stderr, Stdout: execRes.Stdout, Target: target}
	}

	// Persist valid state into REPL history
	if isImport {
		rs.imports = append(rs.imports, trimmed)
	} else if isDecl {
		rs.decls = append(rs.decls, trimmed)
	} else if isLet {
		rs.lets = append(rs.lets, trimmed)
	}

	preview := ""
	if replMod := pa.Modules["gleam_repl_eval"]; replMod != nil {
		if target == TargetJavaScript {
			mjs, _ := CompileModuleToJS(replMod, pa, "repl")
			preview = extractLastFunctionPreview(mjs, "gleam_repl_eval")
		} else {
			erl := CompileModuleToErlang(replMod, pa, "repl")
			preview = extractLastFunctionPreview(erl, "gleam_repl_eval")
		}
	}

	return REPLResult{
		Value:           execRes.ReturnValue,
		Type:            execRes.ReturnType,
		Stdout:          execRes.Stdout,
		Target:          target,
		CompiledPreview: preview,
	}
}

func extractLastFunctionPreview(code, marker string) string {
	idx := strings.Index(code, marker)
	if idx < 0 {
		return code
	}
	return strings.TrimSpace(code[idx:])
}
