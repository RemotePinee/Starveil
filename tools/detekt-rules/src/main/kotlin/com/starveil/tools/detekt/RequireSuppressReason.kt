package com.starveil.tools.detekt

import io.gitlab.arturbosch.detekt.api.CodeSmell
import io.gitlab.arturbosch.detekt.api.Config
import io.gitlab.arturbosch.detekt.api.Debt
import io.gitlab.arturbosch.detekt.api.Entity
import io.gitlab.arturbosch.detekt.api.Issue
import io.gitlab.arturbosch.detekt.api.Rule
import io.gitlab.arturbosch.detekt.api.Severity
import org.jetbrains.kotlin.psi.KtAnnotationEntry
import org.jetbrains.kotlin.psi.KtStringTemplateExpression

/**
 * 约束主源码里的 `@Suppress` / `@SuppressLint`（对应 `config/detekt/detekt.yml` 约定）：
 *
 * 1. 禁止用 `@Suppress` 绕过复杂度与 starveil 视觉令牌规则；
 * 2. 允许的兼容类抑制（如 `DEPRECATION`、`MissingPermission`）必须在紧邻上方或同行写清理由。
 */
class RequireSuppressReason(config: Config = Config.empty) : Rule(config) {

    override val issue: Issue = Issue(
        javaClass.simpleName,
        Severity.CodeSmell,
        "主源码的 @Suppress / @SuppressLint 必须写明理由，且不得绕过复杂度与 starveil 自定义规则。",
        Debt.FIVE_MINS,
    )

    override fun visitAnnotationEntry(annotationEntry: KtAnnotationEntry) {
        super.visitAnnotationEntry(annotationEntry)
        val name = annotationEntry.shortName?.asString()
        val shouldCheck = annotationEntry.isMainSource() && name in SUPPRESS_ANNOTATIONS
        if (!shouldCheck || name == null) return

        val forbidden = annotationEntry.suppressedIds().firstOrNull { it in FORBIDDEN_IDS }
        val message = when {
            forbidden != null ->
                "禁止用 @$name(\"$forbidden\") 绕过规则，请拆分职责或在配置基线中说明。"
            !annotationEntry.hasReasonComment() ->
                "@$name 缺少理由说明：请在紧邻上一行或同行注释写明为何必须抑制。"
            else -> null
        }
        if (message != null) {
            report(CodeSmell(issue, Entity.from(annotationEntry), message))
        }
    }

    private fun KtAnnotationEntry.suppressedIds(): List<String> =
        valueArguments.mapNotNull { arg ->
            val expr = arg.getArgumentExpression() as? KtStringTemplateExpression ?: return@mapNotNull null
            if (expr.hasInterpolation()) return@mapNotNull null
            expr.text.removeSurrounding("\"")
        }

    private fun KtAnnotationEntry.hasReasonComment(): Boolean {
        val text = containingKtFile.text
        val lines = text.lines()
        val lineIndex = lineIndexOf(text, textOffset)
        return lineIndex in lines.indices &&
            (hasInlineComment(lines[lineIndex]) || hasPrecedingComment(lines, lineIndex - 1))
    }

    private fun hasPrecedingComment(lines: List<String>, startIndex: Int): Boolean {
        var cursor = startIndex
        while (cursor >= 0 && lines[cursor].trim().startsWith("@")) {
            cursor--
        }
        return cursor >= 0 && isCommentLine(lines[cursor].trim())
    }

    private fun lineIndexOf(text: String, offset: Int): Int {
        var count = 0
        val limit = offset.coerceAtMost(text.length)
        for (i in 0 until limit) {
            if (text[i] == '\n') count++
        }
        return count
    }

    private fun hasInlineComment(line: String): Boolean {
        val closeParen = line.lastIndexOf(')')
        if (closeParen < 0 || closeParen + 1 >= line.length) return false
        val trailing = line.substring(closeParen + 1).trim()
        return trailing.startsWith("//") || trailing.startsWith("/*")
    }

    private fun isCommentLine(trimmed: String): Boolean =
        trimmed.startsWith("//") ||
            trimmed.startsWith("/*") ||
            trimmed.startsWith("*") ||
            trimmed.endsWith("*/")

    private companion object {
        val SUPPRESS_ANNOTATIONS = setOf("Suppress", "SuppressLint")

        /** 这些规则禁止用 @Suppress 绕过。 */
        val FORBIDDEN_IDS = setOf(
            "NoHardcodedColor",
            "NoBareDp",
            "RequireSuppressReason",
            "LargeClass",
            "LongMethod",
            "LongParameterList",
            "NestedBlockDepth",
            "CyclomaticComplexMethod",
            "ComplexCondition",
        )
    }
}
