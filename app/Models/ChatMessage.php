<?php
namespace App\Models;

use Illuminate\Database\Eloquent\Model;

class ChatMessage extends Model
{
    protected $guarded = ['id'];
    protected $hidden = ['question','answer','device','chat','remote_id','outgoing_id','account_id','target','route_fingerprint','scope','event_key'];
    protected function casts(): array { return ['question'=>'encrypted','answer'=>'encrypted']; }
}
