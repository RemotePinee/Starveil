package com.starveil.feature.assistant

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.starveil.core.data.AssistantRepository
import com.starveil.core.model.AssistantCard
import com.starveil.core.model.AssistantEvent
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** 已完成的一轮历史问答，供多轮对话滚动回看。 */
data class AssistantTurn(
    val id: Long,
    val question: String,
    val answer: String,
    val cards: List<AssistantCard>,
    val error: String?,
    val degradedReason: String?,
)

/** 助手页状态：支持多轮历史、Agent 步骤状态、流式正文、片卡与求片反馈。 */
data class AssistantUiState(
    val input: String = "",
    /** 已发送的当前问题：空串表示尚未开始提问。 */
    val question: String = "",
    val statusText: String? = null,
    val answer: String = "",
    val cards: List<AssistantCard> = emptyList(),
    val isLoading: Boolean = false,
    val error: String? = null,
    /** 服务端降级原因（quota_exceeded / redis_unavailable / ...）；空表示未降级。 */
    val degradedReason: String? = null,
    /** 当前会话内已完成的历史轮次（点新对话清空）。 */
    val history: List<AssistantTurn> = emptyList(),
    /** 未收录影片求片记录：key = 片名，value = 累计求片人数。 */
    val wishlistHits: Map<String, Int> = emptyMap(),
)

/**
 * 助手页 ViewModel。
 */
class AssistantViewModel(
    private val repository: AssistantRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(AssistantUiState())
    val state: StateFlow<AssistantUiState> = _state.asStateFlow()

    private var chatJob: Job? = null
    private var lastMessage: String? = null
    private var nextTurnId: Long = 1L

    fun onInputChange(value: String) = _state.update { it.copy(input = value) }

    fun send() = start(_state.value.input.trim(), archivePrevious = true)

    fun retry() = lastMessage?.let { start(it, archivePrevious = false) }

    fun ask(text: String) = start(text.trim(), archivePrevious = true)

    fun stop() {
        chatJob?.cancel()
        chatJob = null
        _state.update { it.copy(isLoading = false, statusText = null) }
    }

    /** 登记未收录影片求片需求。 */
    fun requestWishlist(card: AssistantCard) {
        val name = card.name.trim()
        if (name.isEmpty() || _state.value.wishlistHits.containsKey(name)) return
        viewModelScope.launch {
            val hits = repository.recordWishlist(name, card.year, card.typeName)
            _state.update { it.copy(wishlistHits = it.wishlistHits + (name to hits)) }
        }
    }

    fun reset() {
        chatJob?.cancel()
        chatJob = null
        lastMessage = null
        _state.value = AssistantUiState()
    }

    private fun start(message: String, archivePrevious: Boolean) {
        if (message.isEmpty() || _state.value.isLoading) return
        lastMessage = message
        chatJob?.cancel()
        _state.update { current ->
            val updatedHistory = if (archivePrevious && current.question.isNotBlank()) {
                current.history + AssistantTurn(
                    id = nextTurnId++,
                    question = current.question,
                    answer = current.answer,
                    cards = current.cards,
                    error = current.error,
                    degradedReason = current.degradedReason,
                )
            } else {
                current.history
            }
            current.copy(
                input = "",
                question = message,
                statusText = null,
                answer = "",
                cards = emptyList(),
                isLoading = true,
                error = null,
                degradedReason = null,
                history = updatedHistory,
            )
        }
        chatJob = viewModelScope.launch {
            try {
                repository.chat(message).collect(::applyEvent)
            } finally {
                _state.update { it.copy(isLoading = false, statusText = null) }
            }
        }
    }

    private fun applyEvent(event: AssistantEvent) {
        when (event) {
            is AssistantEvent.Meta -> _state.update {
                it.copy(degradedReason = if (event.degraded) event.degradedReason else null)
            }
            is AssistantEvent.Status -> _state.update {
                it.copy(statusText = event.text.takeIf { t -> t.isNotBlank() })
            }
            is AssistantEvent.Delta -> _state.update { it.copy(answer = it.answer + event.text) }
            is AssistantEvent.Cards -> _state.update { it.copy(cards = event.cards) }
            AssistantEvent.Done -> _state.update { it.copy(isLoading = false, statusText = null) }
            is AssistantEvent.Error -> _state.update {
                it.copy(isLoading = false, statusText = null, error = event.message)
            }
        }
    }

    companion object {
        fun factory(repository: AssistantRepository): ViewModelProvider.Factory = viewModelFactory {
            initializer { AssistantViewModel(repository) }
        }
    }
}
