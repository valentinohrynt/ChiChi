import { Head } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty, Status } from '../components/Workspace';

type Provider = {
    id: string;
    workspace?: string;
    name: string;
    base_url: string;
    has_key?: boolean;
    enabled: boolean;
    timeout_ms: number;
    revision: string;
};
type Reservation = {
    id: string;
    provider_id: string;
    provider_ref?: string;
    scope?: string;
    service_id: string;
    slot_start: string;
    slot_end: string;
    party_size: number;
    status: string;
    idempotency_key: string;
    created_at: string;
    updated_at: string;
};
type Slot = { id: string; start_at: string; end_at: string; capacity?: number };
type Props = { role: string; enabled?: boolean; providers?: Provider[]; reservations?: Reservation[] };

const csrfHeaders = () => {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    return {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
    };
};
const randomKey = () =>
    typeof crypto.randomUUID === 'function'
        ? crypto.randomUUID()
        : 'book-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2);
const localISO = (offsetMinutes: number) => {
    const d = new Date(Date.now() + offsetMinutes * 60000);
    d.setSeconds(0, 0);
    return d.toISOString();
};

export default function Booking(p: Props) {
    const enabled = p.enabled !== false;
    const providers = p.providers ?? [],
        reservations = p.reservations ?? [];
    const [busy, setBusy] = useState(false),
        [error, setError] = useState(''),
        [notice, setNotice] = useState('');
    const [editing, setEditing] = useState(false);
    const [provider, setProvider] = useState({
        id: '',
        name: '',
        base_url: '',
        api_key: '',
        timeout_ms: '15000',
        enabled: true,
        revision: '',
    });
    const [availability, setAvailability] = useState({
        id: providers[0]?.id ?? '',
        service_id: '',
        date_from: localISO(60),
        date_to: localISO(60 + 24 * 60),
        party_size: '2',
    });
    const [slots, setSlots] = useState<Slot[]>([]);
    const [reservation, setReservation] = useState({
        id: providers[0]?.id ?? '',
        service_id: '',
        slot_start: localISO(24 * 60),
        slot_end: localISO(25 * 60),
        party_size: '2',
        scope: '',
        idempotency_key: randomKey(),
    });
    const [reschedule, setReschedule] = useState({ slot_start: localISO(48 * 60), slot_end: localISO(49 * 60) });

    async function post(body: Record<string, unknown>) {
        setBusy(true);
        setError('');
        setNotice('');
        try {
            const res = await fetch('/admin/booking', {
                method: 'POST',
                credentials: 'same-origin',
                headers: csrfHeaders(),
                body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error ?? 'Booking action failed');
            return data;
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Booking action failed');
            return null;
        } finally {
            setBusy(false);
        }
    }
    async function saveProvider() {
        if (!provider.id.trim() || !provider.name.trim() || !provider.base_url.trim()) {
            setError('Provider ID, name and HTTPS base URL are required.');
            return;
        }
        const saved = await post({
            action: 'provider_save',
            id: provider.id.trim(),
            name: provider.name.trim(),
            base_url: provider.base_url.trim(),
            api_key: provider.api_key,
            timeout_ms: Number(provider.timeout_ms) || 15000,
            enabled: provider.enabled,
            revision: provider.revision,
        });
        if (saved) {
            setNotice('Booking provider saved encrypted.');
            window.location.reload();
        }
    }
    function editProvider(item: Provider) {
        setEditing(true);
        setError('');
        setNotice('');
        setProvider({
            id: item.id,
            name: item.name,
            base_url: item.base_url,
            api_key: '',
            timeout_ms: String(item.timeout_ms || 15000),
            enabled: item.enabled,
            revision: item.revision,
        });
    }
    function clearProvider() {
        setEditing(false);
        setProvider({ id: '', name: '', base_url: '', api_key: '', timeout_ms: '15000', enabled: true, revision: '' });
    }
    async function checkAvailability() {
        setSlots([]);
        const data = await post({
            action: 'availability',
            id: availability.id,
            service_id: availability.service_id,
            date_from: availability.date_from,
            date_to: availability.date_to,
            party_size: Number(availability.party_size),
        });
        if (data) {
            setSlots(data.slots ?? []);
            setNotice(`Provider returned ${(data.slots ?? []).length} available slot(s).`);
        }
    }
    async function createReservation() {
        const data = await post({
            action: 'reserve',
            id: reservation.id,
            service_id: reservation.service_id,
            slot_start: reservation.slot_start,
            slot_end: reservation.slot_end,
            party_size: Number(reservation.party_size),
            scope: reservation.scope,
            idempotency_key: reservation.idempotency_key,
        });
        if (data) {
            setNotice(
                `Reservation ${data.reservation?.id ?? ''} recorded with provider-reported status ${data.reservation?.status ?? 'unknown'}.`,
            );
            setReservation((old) => ({ ...old, idempotency_key: randomKey() }));
            window.location.reload();
        }
    }
    async function cancelReservation(item: Reservation) {
        if (!window.confirm(`Cancel reservation ${item.id} with the booking provider?`)) return;
        const data = await post({ action: 'cancel', reservation_id: item.id, idempotency_key: randomKey() });
        if (data) {
            setNotice('Cancellation confirmed by provider.');
            window.location.reload();
        }
    }
    async function rescheduleReservation(item: Reservation) {
        const data = await post({
            action: 'reschedule',
            reservation_id: item.id,
            slot_start: reschedule.slot_start,
            slot_end: reschedule.slot_end,
            idempotency_key: randomKey(),
        });
        if (data) {
            setNotice(
                `Reservation ${item.id} updated with provider-reported status ${data.reservation?.status ?? 'unknown'}.`,
            );
            window.location.reload();
        }
    }

    if (!enabled)
        return (
            <Workspace role={p.role} section="booking">
                <Head title="ChiChi · Booking & reservations" />
                <PageHead
                    title="Booking & reservations"
                    description="Provider-neutral availability, reservation, cancellation and rescheduling with external provider confirmation."
                />
                <Panel title="Booking integration is disabled">
                    <p>
                        Set <code>CHICHI_BOOKING_ENABLED=true</code> after sandbox acceptance. Existing business request
                        review remains unchanged and never marks an appointment confirmed without provider confirmation.
                    </p>
                </Panel>
            </Workspace>
        );

    return (
        <Workspace role={p.role} section="booking">
            <Head title="ChiChi · Booking & reservations" />
            <PageHead
                title="Booking & reservations"
                description="Call configured booking provider APIs for availability, reservations, cancellation and rescheduling. Provider responses are authoritative."
            />
            {error && (
                <p role="alert" className="cc-notice error">
                    {error}
                </p>
            )}
            {notice && (
                <p role="status" className="cc-notice">
                    {notice}
                </p>
            )}
            <Panel
                title="Booking provider configuration"
                description="Configurations are encrypted at rest. Existing API keys are never shown; leave the key blank to retain it when the base URL is unchanged."
            >
                {providers.length === 0 ? (
                    <Empty>No booking providers configured yet.</Empty>
                ) : (
                    <div className="cc-table">
                        <table>
                            <thead>
                                <tr>
                                    <th>Provider</th>
                                    <th>Base URL</th>
                                    <th>Status</th>
                                    <th>Key</th>
                                    <th>Timeout</th>
                                    <th />
                                </tr>
                            </thead>
                            <tbody>
                                {providers.map((item) => (
                                    <tr key={item.id}>
                                        <td>
                                            <strong>{item.name}</strong>
                                            <p className="cc-hint font-mono text-xs">{item.id}</p>
                                        </td>
                                        <td className="font-mono text-xs break-all">{item.base_url}</td>
                                        <td>
                                            <Status value={item.enabled ? 'enabled' : 'disabled'} />
                                        </td>
                                        <td>{item.has_key ? 'configured' : 'none'}</td>
                                        <td>{item.timeout_ms} ms</td>
                                        <td>
                                            <button className="cc-btn secondary" onClick={() => editProvider(item)}>
                                                Edit
                                            </button>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
                <form
                    className="mt-4"
                    onSubmit={(e) => {
                        e.preventDefault();
                        void saveProvider();
                    }}
                >
                    <div className="cc-grid">
                        <label className="cc-field">
                            Provider ID
                            <input
                                value={provider.id}
                                onChange={(e) => setProvider({ ...provider, id: e.target.value })}
                                pattern="[a-z0-9][a-z0-9_\-]{0,63}"
                                disabled={editing}
                                required
                            />
                        </label>
                        <label className="cc-field">
                            Display name
                            <input
                                value={provider.name}
                                maxLength={120}
                                onChange={(e) => setProvider({ ...provider, name: e.target.value })}
                                required
                            />
                        </label>
                        <label className="cc-field">
                            Base URL
                            <input
                                value={provider.base_url}
                                onChange={(e) => setProvider({ ...provider, base_url: e.target.value })}
                                placeholder="https://bookings.example.com/api"
                                required
                            />
                        </label>
                        <label className="cc-field">
                            API key
                            <input
                                type="password"
                                autoComplete="new-password"
                                value={provider.api_key}
                                onChange={(e) => setProvider({ ...provider, api_key: e.target.value })}
                                placeholder="Blank retains stored key"
                            />
                        </label>
                        <label className="cc-field">
                            Timeout (ms)
                            <input
                                type="number"
                                min={500}
                                max={60000}
                                value={provider.timeout_ms}
                                onChange={(e) => setProvider({ ...provider, timeout_ms: e.target.value })}
                            />
                        </label>
                    </div>
                    <label className="flex gap-2 items-center mt-2 text-sm">
                        <input
                            type="checkbox"
                            checked={provider.enabled}
                            onChange={(e) => setProvider({ ...provider, enabled: e.target.checked })}
                        />{' '}
                        Enabled
                    </label>
                    <div className="cc-actions">
                        <button className="cc-btn" disabled={busy}>
                            {busy ? 'Saving…' : editing ? 'Update provider' : 'Add provider'}
                        </button>
                        {editing && (
                            <button type="button" className="cc-btn secondary" onClick={clearProvider}>
                                Cancel edit
                            </button>
                        )}
                    </div>
                </form>
            </Panel>
            <Panel
                title="Availability lookup"
                description="Calls the provider availability endpoint with a bounded RFC3339 date range and party size."
            >
                {providers.length === 0 ? (
                    <Empty>Configure an enabled provider before checking availability.</Empty>
                ) : (
                    <>
                        <div className="cc-grid">
                            <label className="cc-field">
                                Provider
                                <select
                                    value={availability.id}
                                    onChange={(e) => setAvailability({ ...availability, id: e.target.value })}
                                >
                                    {providers
                                        .filter((x) => x.enabled)
                                        .map((x) => (
                                            <option key={x.id} value={x.id}>
                                                {x.name} ({x.id})
                                            </option>
                                        ))}
                                </select>
                            </label>
                            <label className="cc-field">
                                Service ID
                                <input
                                    value={availability.service_id}
                                    onChange={(e) => setAvailability({ ...availability, service_id: e.target.value })}
                                    required
                                />
                            </label>
                            <label className="cc-field">
                                From (RFC3339)
                                <input
                                    value={availability.date_from}
                                    onChange={(e) => setAvailability({ ...availability, date_from: e.target.value })}
                                    required
                                />
                            </label>
                            <label className="cc-field">
                                To (RFC3339)
                                <input
                                    value={availability.date_to}
                                    onChange={(e) => setAvailability({ ...availability, date_to: e.target.value })}
                                    required
                                />
                            </label>
                            <label className="cc-field">
                                Party size
                                <input
                                    type="number"
                                    min={1}
                                    max={100}
                                    value={availability.party_size}
                                    onChange={(e) => setAvailability({ ...availability, party_size: e.target.value })}
                                />
                            </label>
                        </div>
                        <div className="cc-actions">
                            <button
                                className="cc-btn"
                                disabled={busy || !availability.service_id.trim()}
                                onClick={() => void checkAvailability()}
                            >
                                Check availability
                            </button>
                        </div>
                        {slots.length > 0 && (
                            <div className="cc-table mt-3">
                                <table>
                                    <thead>
                                        <tr>
                                            <th>Slot</th>
                                            <th>Start</th>
                                            <th>End</th>
                                            <th>Capacity</th>
                                            <th />
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {slots.map((slot) => (
                                            <tr key={slot.id}>
                                                <td className="font-mono text-xs">{slot.id}</td>
                                                <td>{slot.start_at}</td>
                                                <td>{slot.end_at}</td>
                                                <td>{slot.capacity ?? '—'}</td>
                                                <td>
                                                    <button
                                                        className="cc-btn secondary"
                                                        onClick={() =>
                                                            setReservation((old) => ({
                                                                ...old,
                                                                id: availability.id,
                                                                service_id: availability.service_id,
                                                                slot_start: slot.start_at,
                                                                slot_end: slot.end_at,
                                                                party_size: availability.party_size,
                                                            }))
                                                        }
                                                    >
                                                        Use slot
                                                    </button>
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                        )}
                    </>
                )}
            </Panel>
            <Panel
                title="Create reservation"
                description="Creates a reservation through the provider with an idempotency key. Status becomes confirmed only when the provider confirms it."
            >
                {providers.length === 0 ? (
                    <Empty>Configure an enabled provider first.</Empty>
                ) : (
                    <>
                        <div className="cc-grid">
                            <label className="cc-field">
                                Provider
                                <select
                                    value={reservation.id}
                                    onChange={(e) => setReservation({ ...reservation, id: e.target.value })}
                                >
                                    {providers
                                        .filter((x) => x.enabled)
                                        .map((x) => (
                                            <option key={x.id} value={x.id}>
                                                {x.name} ({x.id})
                                            </option>
                                        ))}
                                </select>
                            </label>
                            <label className="cc-field">
                                Service ID
                                <input
                                    value={reservation.service_id}
                                    onChange={(e) => setReservation({ ...reservation, service_id: e.target.value })}
                                />
                            </label>
                            <label className="cc-field">
                                Slot start (RFC3339)
                                <input
                                    value={reservation.slot_start}
                                    onChange={(e) => setReservation({ ...reservation, slot_start: e.target.value })}
                                />
                            </label>
                            <label className="cc-field">
                                Slot end (RFC3339)
                                <input
                                    value={reservation.slot_end}
                                    onChange={(e) => setReservation({ ...reservation, slot_end: e.target.value })}
                                />
                            </label>
                            <label className="cc-field">
                                Party size
                                <input
                                    type="number"
                                    min={1}
                                    max={100}
                                    value={reservation.party_size}
                                    onChange={(e) => setReservation({ ...reservation, party_size: e.target.value })}
                                />
                            </label>
                            <label className="cc-field">
                                Customer scope (optional)
                                <input
                                    value={reservation.scope}
                                    maxLength={64}
                                    onChange={(e) => setReservation({ ...reservation, scope: e.target.value })}
                                />
                            </label>
                            <label className="cc-field">
                                Idempotency key
                                <input
                                    value={reservation.idempotency_key}
                                    maxLength={128}
                                    onChange={(e) =>
                                        setReservation({ ...reservation, idempotency_key: e.target.value })
                                    }
                                />
                            </label>
                        </div>
                        <div className="cc-actions">
                            <button
                                className="cc-btn"
                                disabled={busy || !reservation.service_id.trim()}
                                onClick={() => void createReservation()}
                            >
                                Create reservation
                            </button>
                            <button
                                className="cc-btn secondary"
                                onClick={() => setReservation({ ...reservation, idempotency_key: randomKey() })}
                            >
                                New idempotency key
                            </button>
                        </div>
                    </>
                )}
            </Panel>
            <Panel
                title="Reservations"
                description="Provider references and statuses are stored encrypted. Use cancel or reschedule to call the provider and reconcile the local record."
            >
                <div className="cc-grid">
                    <label className="cc-field">
                        Reschedule slot start (RFC3339)
                        <input
                            value={reschedule.slot_start}
                            onChange={(e) => setReschedule({ ...reschedule, slot_start: e.target.value })}
                        />
                    </label>
                    <label className="cc-field">
                        Reschedule slot end (RFC3339)
                        <input
                            value={reschedule.slot_end}
                            onChange={(e) => setReschedule({ ...reschedule, slot_end: e.target.value })}
                        />
                    </label>
                </div>
                {reservations.length === 0 ? (
                    <Empty>No reservations recorded.</Empty>
                ) : (
                    <div className="cc-table mt-3">
                        <table>
                            <thead>
                                <tr>
                                    <th>Reservation</th>
                                    <th>Service</th>
                                    <th>Slot</th>
                                    <th>Party</th>
                                    <th>Status</th>
                                    <th />
                                </tr>
                            </thead>
                            <tbody>
                                {reservations.map((item) => (
                                    <tr key={item.id}>
                                        <td>
                                            <span className="font-mono text-xs">{item.id}</span>
                                            <p className="cc-hint text-xs">
                                                {item.provider_id} · {item.provider_ref ?? 'no provider ref'}
                                            </p>
                                        </td>
                                        <td>{item.service_id}</td>
                                        <td className="text-xs">
                                            {new Date(item.slot_start).toLocaleString()}
                                            <br />
                                            {new Date(item.slot_end).toLocaleString()}
                                        </td>
                                        <td>{item.party_size}</td>
                                        <td>
                                            <Status value={item.status} />
                                        </td>
                                        <td>
                                            {['pending', 'confirmed'].includes(item.status) && (
                                                <>
                                                    <button
                                                        className="cc-btn secondary"
                                                        disabled={busy}
                                                        onClick={() => void rescheduleReservation(item)}
                                                    >
                                                        Reschedule
                                                    </button>
                                                    <button
                                                        className="cc-btn secondary"
                                                        disabled={busy}
                                                        onClick={() => void cancelReservation(item)}
                                                    >
                                                        Cancel
                                                    </button>
                                                </>
                                            )}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
            </Panel>
        </Workspace>
    );
}
