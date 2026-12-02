package com.workhub.forwarder.data

data class SmsPart(
    val sender: String,
    val body: String,
    val timestampMs: Long,
)

data class IncomingSms(
    val sender: String,
    val body: String,
    val timestampMs: Long,
)

/**
 * Reassembles multipart Android SMS broadcasts (multiple PDUs from the same sender)
 * into complete messages while preserving sender order.
 */
object SmsAggregator {
    fun aggregate(parts: List<SmsPart>): List<IncomingSms> {
        if (parts.isEmpty()) return emptyList()

        val grouped = LinkedHashMap<String, MutableList<SmsPart>>()
        for (part in parts) {
            val senderKey = part.sender.trim().ifEmpty { "Unknown" }
            grouped.getOrPut(senderKey) { mutableListOf() }.add(part)
        }

        val result = ArrayList<IncomingSms>(grouped.size)
        for ((sender, senderParts) in grouped) {
            val combinedBody = buildString {
                for (p in senderParts) {
                    append(p.body)
                }
            }.trim()
            if (combinedBody.isEmpty()) continue
            val earliestTs = senderParts
                .map { it.timestampMs }
                .filter { it > 0L }
                .minOrNull() ?: System.currentTimeMillis()
            result.add(IncomingSms(sender = sender, body = combinedBody, timestampMs = earliestTs))
        }
        return result
    }
}
