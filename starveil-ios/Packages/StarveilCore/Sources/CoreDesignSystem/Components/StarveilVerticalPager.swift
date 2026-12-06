import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

/// 竖向整屏分页容器的实时滚动进度（用于驱动单活视频面平滑随手指位移，对齐安卓 `VerticalVideoPager`）。
public struct StarveilPagerMetrics: Equatable, Sendable {
    public let currentPage: Int
    public let settledPage: Int
    public let offsetFraction: CGFloat
    public let pageHeight: CGFloat
    public let isDragging: Bool

    public init(
        currentPage: Int = 0,
        settledPage: Int = 0,
        offsetFraction: CGFloat = 0,
        pageHeight: CGFloat = 0,
        isDragging: Bool = false
    ) {
        self.currentPage = currentPage
        self.settledPage = settledPage
        self.offsetFraction = offsetFraction
        self.pageHeight = pageHeight
        self.isDragging = isDragging
    }
}

/// 原生竖向整屏分页配置（控制 init 参数 <= 5）。
public struct StarveilVerticalPagerConfig: Equatable, Sendable {
    public let pageCount: Int
    public let selectedPage: Int
    public let isScrollEnabled: Bool
    public let reloadToken: Int
    public let layoutVersion: Int

    public init(
        pageCount: Int,
        selectedPage: Int,
        isScrollEnabled: Bool = true,
        reloadToken: Int = 0,
        layoutVersion: Int = 0
    ) {
        self.pageCount = pageCount
        self.selectedPage = selectedPage
        self.isScrollEnabled = isScrollEnabled
        self.reloadToken = reloadToken
        self.layoutVersion = layoutVersion
    }
}

#if canImport(UIKit)
/// 生产级满屏竖向分页器（原生 `UIScrollView(isPagingEnabled = true)` + 仅 3 槽位缓存 `UIHostingController`）：
/// - 彻底杜绝 `UIHostingConfiguration` 反复重建 `@StateObject` 与双倍安全区黑边问题；
/// - 永远只挂载 `[currentPage - 1, currentPage, currentPage + 1]` 最多 3 页，刷 500 页零内存上涨、零 `RBLayer` 爆队列；
/// - `scrollViewDidEndDecelerating` / `scrollViewDidEndDragging` 100% 确定性回调 `onPageSettled`，每次切剧/切集必触发！
public struct StarveilVerticalPager<PageContent: View>: UIViewControllerRepresentable {
    private let config: StarveilVerticalPagerConfig
    private let onMetricsChange: ((StarveilPagerMetrics) -> Void)?
    private let onPageSettled: (Int) -> Void
    private let pageContent: (Int) -> PageContent

    public init(
        config: StarveilVerticalPagerConfig,
        onMetricsChange: ((StarveilPagerMetrics) -> Void)? = nil,
        onPageSettled: @escaping (Int) -> Void,
        @ViewBuilder pageContent: @escaping (Int) -> PageContent
    ) {
        self.config = config
        self.onMetricsChange = onMetricsChange
        self.onPageSettled = onPageSettled
        self.pageContent = pageContent
    }

    public func makeUIViewController(context: Context) -> VerticalPagerViewController {
        let controller = VerticalPagerViewController()
        let builder = pageContent
        controller.configure(
            config: config,
            onMetricsChange: onMetricsChange,
            onPageSettled: onPageSettled,
            pageContent: { AnyView(builder($0)) }
        )
        return controller
    }

    public func updateUIViewController(_ uiViewController: VerticalPagerViewController, context: Context) {
        let builder = pageContent
        uiViewController.configure(
            config: config,
            onMetricsChange: onMetricsChange,
            onPageSettled: onPageSettled,
            pageContent: { AnyView(builder($0)) }
        )
    }
}

@MainActor
public final class VerticalPagerViewController: UIViewController {
    lazy var scrollView: UIScrollView = {
        let sv = UIScrollView(frame: .zero)
        sv.backgroundColor = .clear
        sv.isPagingEnabled = true
        sv.showsVerticalScrollIndicator = false
        sv.showsHorizontalScrollIndicator = false
        sv.contentInsetAdjustmentBehavior = .never
        sv.bounces = true
        sv.alwaysBounceVertical = true
        sv.scrollsToTop = false
        sv.delegate = self
        return sv
    }()

    var pageCount = 0
    var reloadToken = -1
    var layoutVersion = -1
    var lastAppliedConfigPage = -1
    var lastSettledPage = 0
    var lastReportedPage = -1
    var lastWindowCenter = 0
    var isUserInteracting = false
    var lastBoundsSize: CGSize = .zero
    var pendingTargetPage: Int?
    var hostedPages: [Int: UIHostingController<AnyView>] = [:]
    var onMetricsChange: ((StarveilPagerMetrics) -> Void)?
    var onPageSettled: (Int) -> Void = { _ in }
    var pageContent: ((Int) -> AnyView)?

    override public func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .clear
        viewRespectsSystemMinimumLayoutMargins = false
        additionalSafeAreaInsets = .zero
        scrollView.frame = view.bounds
        scrollView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(scrollView)
    }

    override public func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let size = view.bounds.size
        guard size.width > 0, size.height > 0 else { return }
        if size != lastBoundsSize {
            lastBoundsSize = size
            updateContentSize()
            relayoutHostedPages()
            let target = pendingTargetPage ?? lastSettledPage
            scrollSilently(to: target)
            pendingTargetPage = nil
            syncVisibleWindow(around: target, refreshExisting: false)
        } else if let pending = pendingTargetPage {
            scrollSilently(to: pending)
            pendingTargetPage = nil
            syncVisibleWindow(around: pending, refreshExisting: false)
        }
    }

    func configure(
        config: StarveilVerticalPagerConfig,
        onMetricsChange: ((StarveilPagerMetrics) -> Void)?,
        onPageSettled: @escaping (Int) -> Void,
        pageContent: @escaping (Int) -> AnyView
    ) {
        self.onMetricsChange = onMetricsChange
        self.onPageSettled = onPageSettled
        self.pageContent = pageContent
        scrollView.isScrollEnabled = config.isScrollEnabled

        let newCount = max(0, config.pageCount)
        let resetOccurred = reloadToken != config.reloadToken
        let layoutChanged = layoutVersion != config.layoutVersion
        let countChanged = pageCount != newCount
        reloadToken = config.reloadToken
        layoutVersion = config.layoutVersion
        pageCount = newCount

        if resetOccurred {
            applyFullReset(selectedPage: config.selectedPage)
            return
        }
        if countChanged { updateContentSize() }
        applyIncrementalSelection(selectedPage: config.selectedPage, refreshExisting: layoutChanged)
    }

    private func applyFullReset(selectedPage: Int) {
        clearAllHostedPages()
        updateContentSize()
        let clamped = clampedPage(selectedPage)
        lastAppliedConfigPage = clamped
        lastSettledPage = clamped
        lastReportedPage = clamped
        lastWindowCenter = clamped
        scrollOrDefer(to: clamped)
        syncVisibleWindow(around: clamped, refreshExisting: true)
    }

    private func applyIncrementalSelection(selectedPage: Int, refreshExisting: Bool) {
        let clamped = clampedPage(selectedPage)
        let configPageChanged = clamped != lastAppliedConfigPage
        lastAppliedConfigPage = clamped
        let scrolling = isUserInteracting || scrollView.isDragging || scrollView.isDecelerating
        // 仅当父级显式切换了新的 selectedPage（如选集弹窗点集）才编程跳页，绝不拿旧 prop 反杀用户刚滑完的新页。
        if configPageChanged && clamped != lastSettledPage && !scrolling {
            lastSettledPage = clamped
            lastReportedPage = clamped
            scrollOrDefer(to: clamped)
        }
        let center = scrolling ? lastWindowCenter : lastSettledPage
        syncVisibleWindow(around: center, refreshExisting: refreshExisting)
    }

    func updateContentSize() {
        let size = view.bounds.size
        guard size.width > 0, size.height > 0 else { return }
        scrollView.contentSize = CGSize(width: size.width, height: size.height * CGFloat(max(1, pageCount)))
    }

    func relayoutHostedPages() {
        let size = view.bounds.size
        guard size.width > 0, size.height > 0 else { return }
        for (idx, host) in hostedPages {
            host.view.frame = CGRect(x: 0, y: CGFloat(idx) * size.height, width: size.width, height: size.height)
        }
    }

    func syncVisibleWindow(around center: Int, refreshExisting: Bool) {
        guard pageCount > 0, let pageContent else {
            clearAllHostedPages()
            return
        }
        let clamped = clampedPage(center)
        lastWindowCenter = clamped
        let keep = Set(max(0, clamped - 1)...min(pageCount - 1, clamped + 1))

        for (idx, host) in hostedPages where !keep.contains(idx) {
            host.willMove(toParent: nil)
            host.view.removeFromSuperview()
            host.removeFromParent()
            hostedPages.removeValue(forKey: idx)
        }

        let size = view.bounds.size
        for idx in keep.sorted() {
            if let existing = hostedPages[idx] {
                if refreshExisting {
                    existing.rootView = pageContent(idx)
                }
            } else {
                let host = UIHostingController(rootView: pageContent(idx))
                host.view.backgroundColor = .clear
                if #available(iOS 16.4, *) {
                    host.safeAreaRegions = []
                }
                addChild(host)
                if size.width > 0, size.height > 0 {
                    host.view.frame = CGRect(
                        x: 0,
                        y: CGFloat(idx) * size.height,
                        width: size.width,
                        height: size.height
                    )
                }
                scrollView.addSubview(host.view)
                host.didMove(toParent: self)
                hostedPages[idx] = host
            }
        }
    }

    func clearAllHostedPages() {
        for (_, host) in hostedPages {
            host.willMove(toParent: nil)
            host.view.removeFromSuperview()
            host.removeFromParent()
        }
        hostedPages.removeAll()
    }

    func scrollOrDefer(to page: Int) {
        let height = view.bounds.height
        guard height > 1, pageCount > 0 else {
            pendingTargetPage = page
            return
        }
        scrollSilently(to: page)
    }

    func scrollSilently(to page: Int) {
        let height = view.bounds.height
        guard height > 1, pageCount > 0 else { return }
        let clamped = clampedPage(page)
        let targetY = CGFloat(clamped) * height
        if abs(scrollView.contentOffset.y - targetY) > 0.5 {
            scrollView.setContentOffset(CGPoint(x: 0, y: targetY), animated: false)
        }
    }

    func clampedPage(_ page: Int) -> Int {
        guard pageCount > 0 else { return 0 }
        return max(0, min(pageCount - 1, page))
    }
}

extension VerticalPagerViewController: UIScrollViewDelegate {
    public func scrollViewWillBeginDragging(_ scrollView: UIScrollView) {
        isUserInteracting = true
    }

    public func scrollViewDidScroll(_ scrollView: UIScrollView) {
        let height = scrollView.bounds.height
        guard height > 1, pageCount > 0 else { return }
        let rawPage = scrollView.contentOffset.y / height
        let clampedFloat = max(0, min(CGFloat(pageCount - 1), rawPage))
        let basePage = Int(floor(clampedFloat))
        let nearest = clampedPage(Int(round(clampedFloat)))
        if nearest != lastWindowCenter {
            syncVisibleWindow(around: nearest, refreshExisting: false)
        }
        guard let onMetricsChange else { return }
        onMetricsChange(
            StarveilPagerMetrics(
                currentPage: basePage,
                settledPage: lastSettledPage,
                offsetFraction: clampedFloat - CGFloat(basePage),
                pageHeight: height,
                isDragging: scrollView.isDragging || scrollView.isDecelerating
            )
        )
    }

    public func scrollViewDidEndDecelerating(_ scrollView: UIScrollView) {
        commitSettledPage(scrollView)
    }

    public func scrollViewDidEndDragging(_ scrollView: UIScrollView, willDecelerate decelerate: Bool) {
        if !decelerate {
            commitSettledPage(scrollView)
        }
    }

    public func scrollViewDidEndScrollingAnimation(_ scrollView: UIScrollView) {
        commitSettledPage(scrollView)
    }

    private func commitSettledPage(_ scrollView: UIScrollView) {
        isUserInteracting = false
        let height = scrollView.bounds.height
        guard height > 1, pageCount > 0 else { return }
        let index = clampedPage(Int(round(scrollView.contentOffset.y / height)))
        lastSettledPage = index
        syncVisibleWindow(around: index, refreshExisting: false)
        onMetricsChange?(
            StarveilPagerMetrics(
                currentPage: index,
                settledPage: index,
                offsetFraction: 0,
                pageHeight: height,
                isDragging: false
            )
        )
        if index != lastReportedPage {
            lastReportedPage = index
            onPageSettled(index)
        }
    }
}
#else
/// macOS 单元测试编译回落视图。
public struct StarveilVerticalPager<PageContent: View>: View {
    private let config: StarveilVerticalPagerConfig
    private let pageContent: (Int) -> PageContent

    public init(
        config: StarveilVerticalPagerConfig,
        onMetricsChange: ((StarveilPagerMetrics) -> Void)? = nil,
        onPageSettled: @escaping (Int) -> Void,
        @ViewBuilder pageContent: @escaping (Int) -> PageContent
    ) {
        self.config = config
        self.pageContent = pageContent
    }

    public var body: some View {
        if config.pageCount > 0 {
            let safeIdx = max(0, min(config.pageCount - 1, config.selectedPage))
            pageContent(safeIdx)
        }
    }
}
#endif
