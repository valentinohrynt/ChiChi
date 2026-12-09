<a href="{{ $href }}" class="chichi-brand" aria-label="ChiChi {{ $label ?? '' }}">
    <img class="chichi-mark" src="{{ asset('brand/chichi-icon.svg') }}" alt="" width="56" height="56">
    <span class="chichi-brand-label"><strong>ChiChi</strong>@if(!empty($label))<small>{{ $label }}</small>@endif</span>
</a>
