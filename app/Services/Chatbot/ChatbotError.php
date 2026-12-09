<?php

namespace App\Services\Chatbot;

enum ChatbotError: string
{
    case OpenAiModelUnavailable = 'openai_model_unavailable';
    case OpenAiRateLimited = 'openai_rate_limited';
    case OpenAiTimeout = 'openai_timeout';
    case OpenAiProviderError = 'openai_provider_error';
    case OpenAiRefusal = 'openai_refusal';
    case PlannerInvalidOutput = 'planner_invalid_output';
    case PlannerRepairFailed = 'planner_repair_failed';
    case QueryValidationError = 'query_validation_error';
    case QueryExecutionError = 'query_execution_error';
    case ConversationTimeout = 'conversation_timeout';
    case CatalogError = 'catalog_error';
    case MediaValidationError = 'media_validation_error';
    case GowaMediaDownloadError = 'gowa_media_download_error';
    case SynthesisError = 'synthesis_error';
    case DeliveryRejected = 'delivery_rejected';
    case DeliveryDeferred = 'delivery_deferred';
    case PartialDelivery = 'partial_delivery';
    case DeliveryUnknown = 'delivery_unknown';
}
