<?php
// Each key is a stable, operator-defined connection ID, not a channel type.
// Configure secrets outside Git. An empty object retains the legacy GOWA connection.
return ['connections'=>json_decode((string) env('CHICHI_GATEWAYS','{}'),true,32,JSON_THROW_ON_ERROR)];
