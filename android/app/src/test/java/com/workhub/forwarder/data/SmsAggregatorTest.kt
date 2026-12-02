package com.workhub.forwarder.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SmsAggregatorTest {
    @Test
    fun mergesMultipartSmsFromSameSenderInOrder() {
        val parts = listOf(
            SmsPart("+15551234567", "Part 1 of a long ", 2000L),
            SmsPart("+15551234567", "multipart SMS message.", 2100L),
        )

        val result = SmsAggregator.aggregate(parts)
        assertEquals(1, result.size)
        assertEquals("+15551234567", result[0].sender)
        assertEquals("Part 1 of a long multipart SMS message.", result[0].body)
        assertEquals(2000L, result[0].timestampMs)
    }

    @Test
    fun preservesSeparateSendersAndSkipsBlankBodies() {
        val parts = listOf(
            SmsPart("BankOTP", "Code: 123456", 1000L),
            SmsPart("   ", "   ", 1100L),
            SmsPart("+966501234567", "Hello ", 1200L),
            SmsPart("+966501234567", "world 👋", 1250L),
        )

        val result = SmsAggregator.aggregate(parts)
        assertEquals(2, result.size)
        assertEquals("BankOTP", result[0].sender)
        assertEquals("Code: 123456", result[0].body)
        assertEquals("+966501234567", result[1].sender)
        assertEquals("Hello world 👋", result[1].body)
    }
}

class PhoneUtilsTest {
    @Test
    fun normalizesAndValidatesInternationalNumbers() {
        assertEquals("15551234567", PhoneUtils.normalizeDigits("+1 (555) 123-4567"))
        assertEquals("966501234567", PhoneUtils.normalizeDigits("00966 50 123 4567"))
        assertEquals("+966501234567", PhoneUtils.formatE164("00966-50-123-4567"))
        assertTrue(PhoneUtils.isValidInternationalPhone("+15551234567"))
        assertFalse(PhoneUtils.isValidInternationalPhone("12345"))
        assertFalse(PhoneUtils.isValidInternationalPhone(""))
    }
}
