// Package queuerouting provides opt-in, stable conversation queue isolation.
package queuerouting

import (
 "hash/fnv"
 "os"
 "strconv"
)

const Base = "chatbot"
const Social = "chatbot-social"

// Shards is deliberately process-environment-only. All HTTP, scheduler and
// worker processes must inherit the same value. Invalid values disable routing.
func Shards() int {
 n, err := strconv.Atoi(os.Getenv("CHICHI_CHATBOT_QUEUE_SHARDS"))
 if err != nil || n < 2 || n > 8 { return 0 }
 return n
}

func Conversation(scope string) string { return ForScope(scope, Shards()) }
func ForScope(scope string, n int) string {
 if n < 2 || n > 8 || scope == "" { return Base }
 h := fnv.New32a()
 _, _ = h.Write([]byte(scope))
 return Base + "-" + strconv.Itoa(int(h.Sum32()%uint32(n))+1)
}
func SocialQueue() string {
 if Shards() == 0 { return Base }
 return Social
}
// Workers includes the legacy queue so previously serialized jobs drain.
func Workers(n int) []string {
 out := []string{Base}
 if n < 2 || n > 8 { return out }
 for i := 1; i <= n; i++ { out = append(out, Base+"-"+strconv.Itoa(i)) }
 return append(out, Social)
}
