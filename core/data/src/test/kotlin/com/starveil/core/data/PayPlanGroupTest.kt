package com.starveil.core.data

import com.starveil.core.common.AppResult
import com.starveil.core.network.dto.MemberGroupCatalogDto
import com.starveil.core.network.dto.MemberGroupDto
import com.starveil.core.network.dto.MemberPlanDto
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * 套餐目录的"挑哪个组"规则。
 *
 * 单独一个文件：这条规则曾经把组 id 写死成 3，后台换库后价目表整个变空，
 * 会员页看起来像没做套餐区——回归测试必须钉住"能自己找到带套餐的组"。
 */
class PayPlanGroupTest {

    @Test
    fun `plans fall back to the group that owns plans when its id is not 3`() = runTest {
        // 回归：原来只认 group key "3"，后台组被重建（id 变成 1）后价目表整个变空，
        // 会员页连套餐区都渲染不出来。兜底规则必须能自己找到带套餐的组。
        val catalog = MemberGroupCatalogDto(
            list = mapOf(
                "1" to MemberGroupDto(
                    groupId = 1,
                    groupName = "默认会员",
                    groupStatus = 1,
                    plans = listOf(
                        MemberPlanDto(planId = 1, period = "month", days = 30, priceYuan = 29.9),
                    ),
                ),
                "2" to MemberGroupDto(groupId = 2, groupName = "游客", groupStatus = 1),
            ),
        )
        val repository = DefaultPayRepository(FakePayApi(groups = { success(catalog) }), TEST_HOST)

        val plans = (repository.plans() as AppResult.Success).value

        assertEquals(listOf(1), plans.map { it.id })
        assertEquals(1, plans.single().groupId)
    }
}
