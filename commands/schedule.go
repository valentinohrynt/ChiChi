package commands
import(
 "context"
 "app/services/inbox"
 "app/services/integrations"
 "app/services/automation"
 "app/services/campaigns"
 "app/services/social"
 "app/services/indexworker"
 "app/services/datasource"
 "app/services/knowledge"
 "go.laravel.com/schedule"
)
func Schedule(ctx context.Context,s *schedule.Schedule){s.Call("chichi-recover-inbox",inbox.Recover).EveryMinute();s.Call("chichi-retention",inbox.Prune).Daily();s.Call("chichi-social-recovery",social.Recover).EveryMinute();s.Call("chichi-index-recovery",indexworker.Recover).EveryMinute();s.Call("chichi-source-sync",datasource.Schedule).EveryMinute();s.Call("chichi-tool-recovery",integrations.Recover).EveryMinute();s.Call("chichi-automation",automation.Schedule).EveryMinute();s.Call("chichi-campaigns",campaigns.Schedule).EveryMinute();s.Call("chichi-knowledge-websites",knowledge.Schedule).EveryMinute()}
