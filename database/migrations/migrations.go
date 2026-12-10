package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_09_100000_create_chichi_go_tables", Run: createChiChi},
	{Name: "2026_12_09_100001_create_operator_settings", Run: createOperatorSettings},
	{Name: "2026_12_09_100002_add_message_lifecycle", Run: addMessageLifecycle},
	{Name: "2026_12_09_100003_create_business_requests", Run: createBusinessRequests},
	{Name: "2026_12_09_100004_create_operator_media", Run: createOperatorMedia},
	{Name:"2026_12_09_100005_create_memory_metrics",Run:createMemoryMetrics},
 {Name:"2026_12_09_100006_create_vectors",Run:createVectors},
 {Name:"2026_12_09_100007_create_social",Run:createSocial},
 {Name:"2026_12_09_100008_create_operators",Run:createOperators},
 {Name:"2026_12_09_100009_create_legacy_keys",Run:createLegacyKeys},
 {Name:"2026_12_09_100010_create_index_runs",Run:createIndexRuns},
 {Name:"2026_12_09_100011_create_data_sources",Run:createDataSources},
 {Name:"2026_12_09_100012_add_source_images",Run:addSourceImages},
 {Name:"2026_12_09_100013_add_private_reply",Run:addPrivateReply},
 {Name:"2026_12_10_100014_create_agent_documents",Run:createAgentDocuments},
 {Name:"2026_12_10_100015_create_studio_full",Run:createStudioFull},
 {Name:"2026_12_10_100016_create_studio_observability",Run:createStudioObservability},
 {Name:"2026_12_10_100017_create_platform",Run:createPlatform},
 {Name:"2026_12_10_100018_platform_indexes",Run:platformIndexes},
 {Name:"2026_12_10_100019_platform_feedback",Run:platformFeedback},
 {Name:"2026_12_10_100020_integration_oauth",Run:integrationOAuth},
 {Name:"2026_12_10_100021_automation_actions",Run:automationActions},
 {Name:"2026_12_10_100022_contact_access",Run:createContactAccess},
 {Name:"2026_12_10_100023_finance",Run:createFinance},
 {Name:"2026_12_10_100024_campaigns",Run:createCampaigns},
}
