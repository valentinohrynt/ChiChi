import { channelName, stageLabel } from '../lib/labels';
import { Metric, PageHead, Panel } from './Workspace';

type Count = { label: string; total: number };
type Report = {
    csat?: { responses: number; satisfied: number; average: number };
    transitions?: Count[];
    converted?: Count[];
    days: number;
    messages: Count[];
    agents: Count[];
    channels: Count[];
    stages: Count[];
    requests: Count[];
    tools: Count[];
    automations: Count[];
    usage: {
        provider: string;
        model: string;
        calls: number;
        errors: number;
        input_tokens: number;
        output_tokens: number;
        average_ms: number;
    }[];
    daily: { day: string; total: number; sent: number }[];
    conversations: number;
};

export default function SimpleReports({ report: r }: { report?: Report }) {
    if (!r) return <p className="cc-empty">No report data available yet.</p>;
    const totalMessages = (r.messages ?? []).reduce((sum, v) => sum + v.total, 0);
    const sent = (r.messages ?? []).find((v) => v.label === 'sent')?.total ?? 0;
    const activeDaily = (r.daily ?? []).filter((d) => d.total > 0 || d.sent > 0);
    const aiCalls = (r.usage ?? []).reduce((sum, v) => sum + v.calls, 0);
    const deliveryRate = totalMessages > 0 ? Math.round((100 * sent) / totalMessages) : 0;
    const knownChannels = ['gowa', 'whatsapp', 'gramrift', 'instagram', 'telegram', 'email', 'webchat', 'website'];
    const displayChannel = (value: string) =>
        knownChannels.includes(value.toLowerCase()) ? channelName(value) : value;
    return (
        <>
            <PageHead
                title="Reports"
                description="A plain-language view of conversations, delivery performance, customer activity and assistant usage."
            />
            <div className="cc-grid-4">
                <Metric label="Conversations" value={r.conversations} note="Customers who wrote in" />
                <Metric
                    label="Conversation volume"
                    value={totalMessages}
                    note={`Messages in the last ${r.days} days`}
                />
                <Metric label="Delivered replies" value={sent} note={`${deliveryRate}% of messages`} />
                <Metric label="Assistant requests" value={aiCalls} note="Requests handled by your AI service" />
            </div>
            <Panel
                title="Days with conversation activity"
                description="Days with received or delivered messages in the last reporting period."
            >
                {activeDaily.length === 0 ? (
                    <p className="cc-empty">No activity recorded in this period.</p>
                ) : (
                    <div className="cc-table">
                        <table>
                            <thead>
                                <tr>
                                    <th>Day</th>
                                    <th>Messages</th>
                                    <th>Delivered</th>
                                </tr>
                            </thead>
                            <tbody>
                                {activeDaily.map((d) => (
                                    <tr key={d.day}>
                                        <td>{d.day}</td>
                                        <td>{d.total}</td>
                                        <td>{d.sent}</td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
            </Panel>
            <div className="cc-grid">
                <Panel title="Channel performance">
                    {(r.channels ?? []).length === 0 ? (
                        <p className="cc-empty">No channel activity yet.</p>
                    ) : (
                        <div className="cc-inbox-list">
                            {(r.channels ?? []).map((c) => (
                                <div className="cc-inbox-row" key={c.label}>
                                    <div className="cc-inbox-main">
                                        <strong>{displayChannel(c.label)}</strong>
                                    </div>
                                    <span>{c.total}</span>
                                </div>
                            ))}
                        </div>
                    )}
                </Panel>
                <Panel title="Replies by assistant">
                    {(r.agents ?? []).length === 0 ? (
                        <p className="cc-empty">No assistant replies yet.</p>
                    ) : (
                        <div className="cc-inbox-list">
                            {(r.agents ?? []).map((a) => (
                                <div className="cc-inbox-row" key={a.label}>
                                    <div className="cc-inbox-main">
                                        <strong>{a.label}</strong>
                                    </div>
                                    <span>{a.total}</span>
                                </div>
                            ))}
                        </div>
                    )}
                </Panel>
            </div>
            <Panel title="Customer stages" description="Where customers currently are in your customer journey.">
                {(r.stages ?? []).length === 0 ? (
                    <p className="cc-empty">No customer stage data yet.</p>
                ) : (
                    <div className="cc-inbox-list">
                        {(r.stages ?? []).map((s) => (
                            <div className="cc-inbox-row" key={s.label}>
                                <div className="cc-inbox-main">
                                    <strong>{stageLabel(s.label)}</strong>
                                </div>
                                <span>{s.total}</span>
                            </div>
                        ))}
                    </div>
                )}
            </Panel>
            {r.csat?.responses ? (
                <Panel title="Customer satisfaction">
                    <p>
                        {Math.round((100 * r.csat.satisfied) / r.csat.responses)}% of {r.csat.responses} customers who
                        submitted feedback were satisfied (average {(r.csat.average ?? 0).toFixed(2)}/5).
                    </p>
                </Panel>
            ) : null}
        </>
    );
}
