package com.starveil.feature.assistant

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle

internal sealed interface MdBlock {
    data class Heading(val text: String) : MdBlock
    data class Table(val headers: List<String>, val rows: List<List<String>>) : MdBlock
    data class Code(val code: String) : MdBlock
    data class Quote(val text: String) : MdBlock
    data class BulletList(val ordered: Boolean, val items: List<MdListItem>) : MdBlock
    data class Paragraph(val text: String) : MdBlock
}

internal data class MdListItem(
    val marker: String,
    val text: String,
)

private val HEADING_RE = Regex("^#{1,4}\\s+(.+)$")
private val LIST_RE = Regex("^([-*•]|\\d+[.、])\\s+(.+)$")
private val TABLE_SEP_RE = Regex("^\\s*\\|?(?:\\s*:?-{2,}:?\\s*\\|)+\\s*:?-{2,}:?\\s*\\|?\\s*$")
private val INLINE_TOKEN_RE = Regex("(\\*\\*[^*]+\\*\\*|`[^`]+`|《[^》]+》)")

/** 将助手回答拆分为标题、表格、代码块、引用、列表与段落。 */
internal fun parseMarkdownBlocks(raw: String): List<MdBlock> {
    val lines = raw.replace("\r\n", "\n").split("\n")
    val blocks = mutableListOf<MdBlock>()
    var index = 0
    while (index < lines.size) {
        val trimmed = lines[index].trim()
        if (trimmed.isEmpty()) {
            index += 1
        } else {
            val (block, nextIndex) = parseNextBlock(lines, index, trimmed)
            blocks.add(block)
            index = nextIndex
        }
    }
    return blocks
}

private fun parseNextBlock(lines: List<String>, start: Int, trimmed: String): Pair<MdBlock, Int> {
    val heading = HEADING_RE.matchEntire(trimmed)
    val list = LIST_RE.matchEntire(trimmed)
    return when {
        trimmed.startsWith("```") -> parseFencedCode(lines, start)
        heading != null -> MdBlock.Heading(heading.groupValues[1]) to (start + 1)
        isTableStart(lines, start) -> parseTable(lines, start)
        trimmed.startsWith(">") -> parseQuote(lines, start)
        list != null -> parseList(lines, start, list.groupValues[1].first().isDigit())
        else -> parseParagraph(lines, start)
    }
}

private fun parseFencedCode(lines: List<String>, start: Int): Pair<MdBlock.Code, Int> {
    val codeLines = mutableListOf<String>()
    var i = start + 1
    while (i < lines.size && !lines[i].trim().startsWith("```")) {
        codeLines.add(lines[i])
        i += 1
    }
    val next = if (i < lines.size) i + 1 else i
    return MdBlock.Code(codeLines.joinToString("\n")) to next
}

private fun parseTable(lines: List<String>, start: Int): Pair<MdBlock.Table, Int> {
    val headers = splitTableRow(lines[start])
    var i = start + 2
    val rows = mutableListOf<List<String>>()
    while (i < lines.size && isTableBodyRow(lines[i])) {
        rows.add(splitTableRow(lines[i]))
        i += 1
    }
    return MdBlock.Table(headers = headers, rows = rows) to i
}

private fun parseQuote(lines: List<String>, start: Int): Pair<MdBlock.Quote, Int> {
    val quoteLines = mutableListOf<String>()
    var i = start
    while (i < lines.size && lines[i].trim().startsWith(">")) {
        quoteLines.add(lines[i].trim().removePrefix(">").trimStart())
        i += 1
    }
    return MdBlock.Quote(quoteLines.joinToString("\n")) to i
}

private fun parseList(lines: List<String>, start: Int, ordered: Boolean): Pair<MdBlock.BulletList, Int> {
    val items = mutableListOf<MdListItem>()
    var i = start
    while (i < lines.size) {
        val item = matchListItem(lines[i], ordered) ?: break
        items.add(item)
        i += 1
    }
    return MdBlock.BulletList(ordered = ordered, items = items) to i
}

private fun matchListItem(line: String, ordered: Boolean): MdListItem? {
    val match = LIST_RE.matchEntire(line.trim()) ?: return null
    val marker = match.groupValues[1]
    return if (marker.first().isDigit() == ordered) {
        MdListItem(marker = marker, text = match.groupValues[2])
    } else {
        null
    }
}

private fun parseParagraph(lines: List<String>, start: Int): Pair<MdBlock.Paragraph, Int> {
    val paraLines = mutableListOf(lines[start].trim())
    var i = start + 1
    while (i < lines.size && !isBlockBoundary(lines, i)) {
        paraLines.add(lines[i].trim())
        i += 1
    }
    return MdBlock.Paragraph(paraLines.joinToString("\n")) to i
}

private fun isBlockBoundary(lines: List<String>, index: Int): Boolean {
    val next = lines[index].trim()
    val isTextStart = next.startsWith("```") || next.startsWith(">")
    val isStructStart = HEADING_RE.matches(next) || LIST_RE.matches(next)
    return next.isEmpty() || isTextStart || isStructStart || isTableStart(lines, index)
}

private fun isTableStart(lines: List<String>, index: Int): Boolean {
    val nextLine = lines.getOrNull(index + 1) ?: return false
    return lines[index].contains("|") && TABLE_SEP_RE.matches(nextLine)
}

private fun isTableBodyRow(line: String): Boolean =
    line.contains("|") && line.trim().isNotEmpty()

private fun splitTableRow(line: String): List<String> =
    line.trim().removePrefix("|").removeSuffix("|").split("|").map { it.trim() }

/** 渲染行内 Markdown（**加粗**、`行内代码`、《片名》）并在流式末尾附带闪烁光标。 */
internal fun buildInlineMarkdown(
    text: String,
    primary: Color,
    cursorColor: Color,
    showCursor: Boolean,
): AnnotatedString = buildAnnotatedString {
    var cursor = 0
    for (match in INLINE_TOKEN_RE.findAll(text)) {
        if (match.range.first > cursor) {
            append(text.substring(cursor, match.range.first))
        }
        appendInlineToken(token = match.value, primary = primary)
        cursor = match.range.last + 1
    }
    if (cursor < text.length) {
        append(text.substring(cursor))
    }
    if (showCursor) {
        withStyle(SpanStyle(color = cursorColor, fontWeight = FontWeight.Bold)) {
            append(" ▍")
        }
    }
}

private fun AnnotatedString.Builder.appendInlineToken(token: String, primary: Color) {
    when {
        isDelimited(token, "**") -> withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) {
            append(token.substring(2, token.length - 2))
        }
        isDelimited(token, "`") -> withStyle(SpanStyle(color = primary, fontFamily = FontFamily.Monospace)) {
            append(token.substring(1, token.length - 1))
        }
        else -> withStyle(SpanStyle(color = primary, fontWeight = FontWeight.Medium)) {
            append(token)
        }
    }
}

private fun isDelimited(token: String, delim: String): Boolean =
    token.length > delim.length * 2 && token.startsWith(delim) && token.endsWith(delim)
