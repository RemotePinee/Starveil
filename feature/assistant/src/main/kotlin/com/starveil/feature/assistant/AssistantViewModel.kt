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

/** 助手页状态：一句话回答 + 结果卡；错误与降级都只影响提示，不把页面打成错误页。 */
data class AssistantUiState(
    val input: String = "",
    val answer: String = "",
    val cards: List<AssistantCard> = emptyList(),
    val isLoading: Boolean = false,
    val error: String? = null,
    /** 服务端降级原因（quota_exceeded / redis_unavailable / ...）；空表示未降级。 */
    val degradedReason: String? = null,
)

/**
 * 助手页 ViewModel。
 *
 * 只消费 [AssistantRepository] 的事件流：meta 记降级、delta 追加文本、cards 换卡片、
 * done 收尾、error 显示一句可重试的提示。配额与降级判定全在服务端，这里不重复实现。
 */
class AssistantViewModel(
    private val repository: AssistantRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(AssistantUiState())
    val state: StateFlow<AssistantUiState> = _state.asStateFlow()

    private var chatJob: Job? = null
    private var lastMessage: String? = null

    fun onInputChange(value: String) = _state.update { it.copy(input = value) }

    /** 发送当前输入；在途时忽略重复点击。 */
    fun send() = start(_state.value.input.trim())

    /** 错误态重试上一句。 */
    fun retry() = lastMessage?.let(::start)

    private fun start(message: String) {
        if (message.isEmpty() || _state.value.isLoading) return
        lastMessage = message
        chatJob?.cancel()
        _state.update {
            it.copy(
                input = "",
                answer = "",
                cards = emptyList(),
                isLoading = true,
                error = null,
                degradedReason = null,
            )
        }
        chatJob = viewModelScope.launch {
            try {
                repository.chat(message).collect(::applyEvent)
            } finally {
                // 流被取消或服务端没发 done 时也要把 loading 收掉，不能一直转圈
                _state.update { it.copy(isLoading = false) }
            }
        }
    }

    private fun applyEvent(event: AssistantEvent) {
        when (event) {
            is AssistantEvent.Meta -> _state.update {
                it.copy(degradedReason = if (event.degraded) event.degradedReason else null)
            }
            is AssistantEvent.Delta -> _state.update { it.copy(answer = it.answer + event.text) }
            is AssistantEvent.Cards -> _state.update { it.copy(cards = event.cards) }
            AssistantEvent.Done -> _state.update { it.copy(isLoading = false) }
            is AssistantEvent.Error -> _state.update {
                it.copy(isLoading = false, error = event.message)
            }
        }
    }

    companion object {
        fun factory(repository: AssistantRepository): ViewModelProvider.Factory = viewModelFactory {
            initializer { AssistantViewModel(repository) }
        }
    }
}
