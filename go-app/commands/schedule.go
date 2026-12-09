package commands
import(
 "context"
 "app/services/inbox"
 "app/services/social"
 "go.laravel.com/schedule"
)
func Schedule(ctx context.Context,s *schedule.Schedule){s.Call("chichi-recover-inbox",inbox.Recover).EveryMinute();s.Call("chichi-retention",inbox.Prune).Daily();s.Call("chichi-social-recovery",social.Recover).EveryMinute()}
