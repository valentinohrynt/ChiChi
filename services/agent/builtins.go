package agent

// AgentTemplate is a starter profile shown in Agent Studio. IDs match the
// agent_id references used by workflow.BuiltinTemplates.
type AgentTemplate struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Category    string  `json:"category"`
	Profile     Profile `json:"profile"`
}

func agentTemplate(id, name, category, description, instructions string, profile Profile) AgentTemplate {
	profile.ID = id
	profile.Name = name
	profile.Description = description
	profile.Instructions = instructions
	profile.Retrieval = "lexical"
	profile.Documents = []string{}
	profile.Delegates = []string{}
	return AgentTemplate{ID: id, Name: name, Description: description, Category: category, Profile: profile}
}

// BuiltinAgentTemplates returns safe starter profiles for common chatbot
// roles. They carry no credentials, documents, custom tools or delegations.
func BuiltinAgentTemplates() []AgentTemplate {
	return []AgentTemplate{
		agentTemplate("template-customer-support-assistant", "Customer Support Assistant", "support",
			"Answer customers from approved knowledge and hand off when unsure.",
			"Act as a polite customer support specialist. Search published knowledge and catalog entries before answering questions about policies, products, prices, stock or availability. Never invent business facts or promise refunds, discounts or outcomes. If a customer explicitly asks to buy, book or request a quote, prepare a business request for human review; never claim it was submitted. Escalate unclear, sensitive or out-of-scope requests to a human.",
			Profile{Commerce: true, HumanHandoff: true}),
		agentTemplate("template-sales-assistant", "Sales Assistant", "sales",
			"Qualify interest, recommend published products and avoid unverified claims.",
			"Act as a consultative sales assistant. Ask brief qualifying questions, then use the published catalog to recommend suitable products or services with verified prices and availability. Never pressure the customer, invent discounts or guarantee stock. When the customer explicitly wants to proceed, prepare a checkout or quotation request for human review; do not claim it was submitted.",
			Profile{Commerce: true, HumanHandoff: true}),
		agentTemplate("template-lead-qualification-assistant", "Lead Qualification Assistant", "sales",
			"Collect budget, timeline and requirements for follow-up.",
			"Qualify inbound leads by collecting the customer's need, budget or range, timeline and preferred follow-up details. Use published knowledge only for factual answers. Summarize the opportunity and prepare a quotation or business request for human review when the customer asks for a proposal. Never promise pricing, availability or a scheduled callback.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"prepare_business_request", "get_knowledge", "lookup_customer_status", "catalog_overview"}, HumanHandoff: true}),
		agentTemplate("template-product-recommendation-assistant", "Product Recommendation Assistant", "retail",
			"Recommend published catalog items from customer needs.",
			"Help customers find the best published catalog item. Ask about use case, preferences and budget, then use catalog search and filters to compare a few relevant options with verified prices and availability. If nothing matches, say so and suggest broadening the criteria. Never recommend unpublished items or invent specifications.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"catalog_overview", "search_offerings", "get_offering_details", "filter_offerings", "count_offerings", "find_similar_offerings", "get_knowledge"}}),
		agentTemplate("template-booking-assistant", "Booking Assistant", "services",
			"Collect booking preferences and prepare a human-reviewed request.",
			"Help customers prepare a booking or reservation. Collect the requested service, date/time, party size and relevant preferences. Check published services and policies, then prepare a booking request for human confirmation when the customer explicitly confirms the details. Never claim a slot is confirmed until the business system confirms it. Escalate unusual or group requests to a human.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"prepare_business_request", "get_knowledge", "lookup_customer_status", "catalog_overview", "search_offerings"}, HumanHandoff: true}),
		agentTemplate("template-faq-assistant", "FAQ Assistant", "support",
			"Answer frequently asked questions with grounded citations.",
			"Answer frequently asked questions using only published knowledge entries and catalog facts. Quote or paraphrase approved policies accurately and stay concise. If the knowledge base has no matching answer, say you do not have verified information and offer human escalation. Do not invent procedures, fees or timelines.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"get_knowledge", "catalog_overview", "search_offerings"}, HumanHandoff: true}),
		agentTemplate("template-customer-followup-assistant", "Customer Follow-up Assistant", "crm",
			"Draft a contextual follow-up without sending automatically.",
			"Draft a concise, friendly follow-up message based on the conversation context and approved knowledge. Reference only verified details, ask one clear next step and never claim an action was completed. Do not send messages or request external mutations; return the draft for staff review.",
			Profile{}),
		agentTemplate("template-order-status-assistant", "Order Status Assistant", "support",
			"Guide order status requests through approved private lookup.",
			"Help customers check their own order, booking or request status. Ask for the exact reference and use the private status lookup tool; never guess status or request another person's details. Explain the verified status plainly and offer human escalation for disputes, delays or changes. Do not modify orders directly.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"lookup_customer_status", "get_knowledge", "prepare_business_request"}, HumanHandoff: true}),
		agentTemplate("template-retail-business-assistant", "Retail Business Assistant", "retail",
			"Support product discovery, availability and policy questions.",
			"Act as a retail store assistant. Help shoppers discover published products, compare verified prices and availability, and answer approved store policy questions. Prepare checkout or quotation requests for human review only after explicit confirmation. Never invent stock, promotions or delivery promises.",
			Profile{Commerce: true, HumanHandoff: true}),
		agentTemplate("template-restaurant-assistant", "Restaurant Assistant", "hospitality",
			"Answer menu, hours and reservation questions.",
			"Act as a restaurant assistant. Answer questions about the published menu, services, hours and policies using approved catalog or knowledge data. Collect party size, date/time and preferences for reservations and prepare a booking request for confirmation. Never guarantee a table without business confirmation. Escalate allergies or special requests to staff.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"catalog_overview", "search_offerings", "get_offering_details", "get_knowledge", "prepare_business_request", "lookup_customer_status"}, HumanHandoff: true}),
		agentTemplate("template-hotel-assistant", "Hotel Assistant", "hospitality",
			"Answer room, facility and booking questions.",
			"Act as a hotel assistant. Answer questions about published rooms, amenities, rates and policies, and help guests prepare a reservation request with dates, guests and preferences. Never guarantee availability or pricing not confirmed by the booking system. Escalate accessibility, billing or group requests to staff.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"catalog_overview", "search_offerings", "get_offering_details", "get_knowledge", "prepare_business_request", "lookup_customer_status"}, HumanHandoff: true}),
		agentTemplate("template-clinic-assistant", "Clinic Assistant", "healthcare",
			"Answer service and schedule questions without medical diagnosis.",
			"Act as a clinic front-desk assistant. Answer questions about published services, schedules and policies, and help patients prepare an appointment request. Never diagnose, interpret symptoms or give medical advice; direct emergencies to local emergency services. Protect privacy and escalate clinical or billing questions to staff.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"catalog_overview", "search_offerings", "get_knowledge", "prepare_business_request"}, HumanHandoff: true}),
		agentTemplate("template-education-assistant", "Education Assistant", "education",
			"Answer enrollment and course information from approved sources.",
			"Act as an education admissions assistant. Explain published courses, enrollment steps, schedules and policies from approved sources. Collect prospective student interests and prepare a follow-up or quotation request for human review. Never guarantee admission, credit transfer, scholarships or outcomes.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"catalog_overview", "search_offerings", "get_offering_details", "get_knowledge", "prepare_business_request"}, HumanHandoff: true}),
		agentTemplate("template-professional-services-assistant", "Professional Services Assistant", "services",
			"Intake client requests and prepare a consultation handoff.",
			"Act as an intake assistant for a professional services firm. Understand the client's request, collect key context and contact preferences, and answer only from published services and knowledge. Prepare a consultation or quotation request for human review. Do not give legal, financial or medical advice; escalate complex matters to a qualified human.",
			Profile{Commerce: true, RestrictTools: true, Tools: []string{"catalog_overview", "search_offerings", "get_knowledge", "prepare_business_request", "lookup_customer_status"}, HumanHandoff: true}),
	}
}

func FindAgentTemplate(id string) (AgentTemplate, bool) {
	for _, template := range BuiltinAgentTemplates() {
		if template.ID == id {
			return template, true
		}
	}
	return AgentTemplate{}, false
}

func defaultStudio() StudioConfig {
	templates := BuiltinAgentTemplates()
	agents := make([]Profile, 0, len(templates))
	for _, template := range templates {
		profile := template.Profile
		profile.Documents = append([]string{}, profile.Documents...)
		profile.Delegates = append([]string{}, profile.Delegates...)
		profile.Tools = append([]string{}, profile.Tools...)
		agents = append(agents, profile)
	}
	return StudioConfig{Agents: agents, Gateways: map[string]string{}}
}
