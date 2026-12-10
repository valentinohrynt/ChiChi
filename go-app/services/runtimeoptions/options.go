// Package runtimeoptions carries installation-specific opt-in settings
// read by Laravel's Env loader, without exporting secrets to child processes.
package runtimeoptions
import("os";"sync")
var mu sync.RWMutex
var current=map[string]string{}
func Configure(values map[string]string){mu.Lock();defer mu.Unlock();current=map[string]string{};for k,v:=range values{current[k]=v}}
func Get(key string)string{mu.RLock();v,ok:=current[key];mu.RUnlock();if ok{return v};return os.Getenv(key)}
