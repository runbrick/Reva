package script

import (
	"crypto/rand"
	"embed"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

//go:embed builtins/dist/*.js builtins/NOTICES.txt
var bundles embed.FS

// Only immutable compiled programs are shared. Each VM initializes its own exports.
var programs sync.Map

func (r *runner) builtin(name string) goja.Value {
	if strings.ContainsAny(name, "/\\.") {
		return goja.Undefined()
	}
	program, ok := programs.Load(name)
	if !ok {
		src, err := bundles.ReadFile("builtins/dist/" + name + ".js")
		if err != nil {
			return goja.Undefined()
		}
		code := "(function(window,self,process){var module={exports:{}},exports=module.exports;\n" + string(src) + "\nreturn module.exports;})"
		compiled, err := goja.Compile(name+".js", code, false)
		if err != nil {
			panic(r.vm.NewGoError(err))
		}
		program, _ = programs.LoadOrStore(name, compiled)
	}
	value, err := r.vm.RunProgram(program.(*goja.Program))
	if err != nil {
		panic(err)
	}
	return value
}

func randomBytes(n int) []byte {
	if n < 0 || n > 65536 {
		return nil
	}
	b := make([]byte, n)
	rand.Read(b)
	return b
}

type scheduled struct {
	at     time.Time
	repeat time.Duration
	fn     goja.Callable
}

func (r *runner) schedule(fn goja.Callable, ms int64, repeat bool) int64 {
	if fn == nil || len(r.timers) >= 1024 {
		panic(r.vm.NewTypeError("Invalid callback or too many pending timers"))
	}
	delay := time.Duration(min(max(ms, 0), 1<<31)) * time.Millisecond
	item := scheduled{at: time.Now().Add(delay), fn: fn}
	if repeat {
		item.repeat = max(delay, time.Millisecond)
	}
	r.nextTimer++
	r.timers[r.nextTimer] = item
	return r.nextTimer
}

// Callbacks run serially on the VM owner, under the original script budget.
func (r *runner) drainTimers() error {
	for len(r.timers) > 0 {
		var id int64
		var next scheduled
		for k, t := range r.timers {
			if id == 0 || t.at.Before(next.at) || t.at.Equal(next.at) && k < id {
				id, next = k, t
			}
		}
		if !time.Now().Before(r.deadline) {
			return ErrTimeout
		}
		select {
		case <-r.ctx.Done():
			return r.ctx.Err()
		case <-time.After(min(time.Until(next.at), time.Until(r.deadline))):
		}
		if !time.Now().Before(r.deadline) {
			return ErrTimeout
		}
		delete(r.timers, id)
		if next.repeat > 0 {
			next.at = time.Now().Add(next.repeat)
			r.timers[id] = next
		}
		if _, err := next.fn(goja.Undefined()); err != nil {
			return err
		}
	}
	return nil
}
