<?php
namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ChatMessage extends Model
{
    protected $guarded = ['id'];
    protected $hidden = ['question','answer','device','chat','remote_id','outgoing_id','account_id','target','route_fingerprint','scope','event_key','sender_id','quoted_id','buffered_question','photo_plan','photo_receipts','preference_snapshot','attachment_id','transcript'];
    protected function casts(): array { return ['question'=>'encrypted','answer'=>'encrypted','buffered_question'=>'encrypted','manual_reply'=>'boolean','photo_plan'=>'encrypted:array','photo_receipts'=>'encrypted:array','preference_snapshot'=>'encrypted:array','transcript'=>'encrypted']; }
}
