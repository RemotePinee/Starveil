import SwiftUI

/// 浮空 Dock 的搜索交互回调集合（控制 init 参数 <= 5）。
public struct StarveilDockSearchActions: Sendable {
    public let onExit: @MainActor @Sendable () -> Void
    public let onSubmit: @MainActor @Sendable () -> Void

    public init(
        onExit: @escaping @MainActor @Sendable () -> Void = {},
        onSubmit: @escaping @MainActor @Sendable () -> Void = {}
    ) {
        self.onExit = onExit
        self.onSubmit = onSubmit
    }
}

/// 底部浮空液态玻璃 Dock 与搜索栏统一组件：
/// 首页 / 短剧 / 搜索三态严格保持相同的 48pt 高度与底部基线，消除原生 UITabBar（62pt）与搜索态（48pt）的高低跳变。
public struct StarveilFloatingDock: View {
    @Environment(\.starveilTheme) private var theme
    @Namespace private var dockNamespace
    @FocusState private var isSearchFocused: Bool

    @Binding private var selectedTabId: String
    @Binding private var searchKeyword: String
    private let lastContentTabId: String
    private let isHidden: Bool
    private let searchActions: StarveilDockSearchActions

    private let barHeight: CGFloat = 48

    public init(
        selectedTabId: Binding<String>,
        searchKeyword: Binding<String>,
        lastContentTabId: String,
        isHidden: Bool,
        searchActions: StarveilDockSearchActions = StarveilDockSearchActions()
    ) {
        _selectedTabId = selectedTabId
        _searchKeyword = searchKeyword
        self.lastContentTabId = lastContentTabId
        self.isHidden = isHidden
        self.searchActions = searchActions
    }

    private var isSearchActive: Bool { selectedTabId == "__search" }

    public var body: some View {
        dockContainer
            .padding(.horizontal, 20)
            .padding(.bottom, 6)
            .opacity(isHidden ? 0 : 1)
            .offset(y: isHidden ? 28 : 0)
            .allowsHitTesting(!isHidden)
            .animation(.spring(response: 0.28, dampingFraction: 0.88), value: isHidden)
            .animation(.spring(response: 0.28, dampingFraction: 0.92), value: isSearchActive)
            .onChange(of: selectedTabId) { newTab in
                if newTab == "__search" {
                    Task { @MainActor in
                        // 等 0.28s 液态玻璃胶囊形变完整落定后再唤起键盘，彻底避免键盘抬升打断形变动画。
                        try? await Task.sleep(for: .milliseconds(300))
                        if selectedTabId == "__search" {
                            isSearchFocused = true
                        }
                    }
                } else {
                    isSearchFocused = false
                }
            }
    }

    @ViewBuilder
    private var dockContainer: some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            GlassEffectContainer(spacing: 12) {
                dockRow
            }
        } else {
            dockRow
        }
        #else
        dockRow
        #endif
    }

    private var dockRow: some View {
        HStack(spacing: 10) {
            if isSearchActive {
                searchBackCircle
                searchInputCapsule
                searchCloseCircle
            } else {
                primaryTabsCapsule
                Spacer(minLength: 0)
                searchTriggerCircle
            }
        }
    }
}

private extension StarveilFloatingDock {
    var primaryTabsCapsule: some View {
        HStack(spacing: 4) {
            tabPillButton(id: "home", title: "首页", icon: "house.fill")
            tabPillButton(id: "shortplay", title: "短剧", icon: "film.stack")
        }
        .padding(.horizontal, 4)
        .frame(height: barHeight)
        .animation(.spring(response: 0.26, dampingFraction: 0.88), value: selectedTabId)
        .dockGlassCapsule()
        .dockMorphID("dock.primary", in: dockNamespace)
    }

    func tabPillButton(id: String, title: String, icon: String) -> some View {
        let isSelected = selectedTabId == id
        return Button {
            guard selectedTabId != id else { return }
            selectedTabId = id
        } label: {
            HStack(spacing: 6) {
                Image(systemName: icon)
                    .font(.system(size: 15, weight: .semibold))
                Text(title)
                    .font(.subheadline.weight(.semibold))
                    .lineLimit(1)
            }
            .foregroundStyle(isSelected ? theme.onImage : theme.onImageSubtle)
            .padding(.horizontal, 16)
            .frame(height: 40)
            .background {
                if isSelected {
                    Capsule()
                        .fill(theme.onImage.opacity(0.16))
                        .matchedGeometryEffect(id: "activeTabBg", in: dockNamespace)
                }
            }
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    var searchTriggerCircle: some View {
        Button {
            selectedTabId = "__search"
        } label: {
            Image(systemName: "magnifyingglass")
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(theme.onImage)
                .frame(width: barHeight, height: barHeight)
                .contentShape(Circle())
                .dockGlassCircle()
        }
        .buttonStyle(.plain)
        .dockMorphID("dock.search", in: dockNamespace)
        .accessibilityLabel("搜索")
    }

    var searchBackCircle: some View {
        let icon = lastContentTabId == "shortplay" ? "film.stack" : "house.fill"
        return Button {
            exitSearchSmoothly()
        } label: {
            Image(systemName: icon)
                .font(.system(size: 17, weight: .semibold))
                .foregroundStyle(theme.onImage)
                .frame(width: barHeight, height: barHeight)
                .contentShape(Circle())
                .dockGlassCircle()
        }
        .buttonStyle(.plain)
        .dockMorphID("dock.primary", in: dockNamespace)
        .accessibilityLabel("返回")
    }

    var searchInputCapsule: some View {
        HStack(spacing: 8) {
            Image(systemName: "magnifyingglass")
                .font(.system(size: 16, weight: .medium))
                .foregroundStyle(theme.onImageSubtle)
            TextField(
                "",
                text: $searchKeyword,
                prompt: Text("电影、剧集、演员…").foregroundColor(theme.onImageFaint)
            )
            .font(.subheadline)
            .foregroundStyle(theme.onImage)
            .tint(theme.onImage)
            .submitLabel(.search)
            .focused($isSearchFocused)
            .onSubmit {
                searchActions.onSubmit()
            }
        }
        .padding(.horizontal, 14)
        .frame(maxWidth: .infinity)
        .frame(height: barHeight)
        .contentShape(Capsule())
        .onTapGesture { isSearchFocused = true }
        .dockGlassCapsule()
        .dockMorphID("dock.search", in: dockNamespace)
    }

    var searchCloseCircle: some View {
        Button {
            if !searchKeyword.isEmpty {
                searchKeyword = ""
                isSearchFocused = true
            } else {
                exitSearchSmoothly()
            }
        } label: {
            Image(systemName: "xmark")
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(theme.onImage)
                .frame(width: barHeight, height: barHeight)
                .contentShape(Circle())
                .dockGlassCircle()
        }
        .buttonStyle(.plain)
        .dockMorphID("dock.close", in: dockNamespace)
        .transition(.scale(scale: 0.72).combined(with: .opacity))
        .accessibilityLabel(searchKeyword.isEmpty ? "关闭搜索" : "清空关键词")
    }

    func exitSearchSmoothly() {
        let wasFocused = isSearchFocused
        isSearchFocused = false
        guard wasFocused else {
            searchActions.onExit()
            return
        }
        Task { @MainActor in
            try? await Task.sleep(for: .milliseconds(40))
            if selectedTabId == "__search" {
                searchActions.onExit()
            }
        }
    }
}

private extension View {
    @ViewBuilder
    func dockGlassCapsule() -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            self.glassEffect(.regular.interactive(), in: Capsule())
        } else {
            self.starveilGlassCapsule(clear: false)
        }
        #else
        self.starveilGlassCapsule(clear: false)
        #endif
    }

    @ViewBuilder
    func dockGlassCircle() -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            self.glassEffect(.regular.interactive(), in: Circle())
        } else {
            self.starveilGlassCircle()
        }
        #else
        self.starveilGlassCircle()
        #endif
    }

    @ViewBuilder
    func dockMorphID(_ id: String, in namespace: Namespace.ID) -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            self.glassEffectID(id, in: namespace)
        } else {
            self
        }
        #else
        self
        #endif
    }
}
