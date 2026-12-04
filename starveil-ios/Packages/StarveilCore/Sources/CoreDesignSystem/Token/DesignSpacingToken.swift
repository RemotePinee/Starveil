import CoreCommon
import SwiftUI

/// 设计令牌目录占位，仅此目录允许定义颜色与尺寸字面量。
public enum DesignSpacingToken {
    public static let none: CGFloat = 0
    public static let xxs: CGFloat = 4
    public static let xs: CGFloat = 8
    public static let sm: CGFloat = 12
    public static let md: CGFloat = 16
    public static let lg: CGFloat = 20
    public static let xl: CGFloat = 24
    public static let xxl: CGFloat = 32
    public static let stroke: CGFloat = 1
    public static let strokeBold: CGFloat = 1.5
}
