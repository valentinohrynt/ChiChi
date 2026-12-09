@extends('layout-operations')
@section('title','Business requests')
@section('content')
<section><p>Checkout, booking and quotation requests. Received is not a payment or guaranteed reservation.</p><div class="table"><table><tr><th>Reference</th><th>Gateway</th><th>Kind</th><th>State</th><th>Created</th></tr>@foreach($rows as $row)<tr><td><a href="/admin/requests/{{ $row->id }}">{{ $row->id }}</a></td><td>{{ $row->gateway_id }}</td><td>{{ $row->kind }}</td><td>{{ $row->status }}</td><td>{{ $row->created_at }}</td></tr>@endforeach</table></div>@if($rows->previousPageUrl())<a href="{{ $rows->previousPageUrl() }}">Previous</a>@endif · {{ $rows->currentPage() }} / {{ $rows->lastPage() }} · @if($rows->nextPageUrl())<a href="{{ $rows->nextPageUrl() }}">Next</a>@endif</section>
@endsection