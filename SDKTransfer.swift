import Foundation
import Darwin

/// A single installation uses one transfer object. Only cancel() may run concurrently.
final class SDKTransfer: @unchecked Sendable {
    private let lock = NSLock()
    private var cancelled = false
    private var current: URLSessionDataTask?

    init() {}

    func cancel() {
        lock.lock()
        cancelled = true
        let task = current
        lock.unlock()
        task?.cancel()
    }

    func checkCancellation() throws {
        lock.lock()
        defer { lock.unlock() }
        if cancelled { throw Failure("已取消安装。") }
    }

    private func validate(_ url: URL, suffix: String) throws {
        try checkCancellation()
        guard Self.acceptsRedirect(url),
              let parts = URLComponents(url: url, resolvingAgainstBaseURL: true),
              parts.host?.lowercased() == "dl.google.com", parts.query == nil,
              parts.percentEncodedPath.hasPrefix("/android/repository/"),
              parts.percentEncodedPath.hasSuffix(suffix),
              parts.percentEncodedPath.dropFirst().split(separator: "/", omittingEmptySubsequences: false)
                .allSatisfy({ component in
                    !component.isEmpty && component != "." && component != ".." &&
                    component.allSatisfy { $0.isASCII && ($0.isLetter || $0.isNumber || "-_.+".contains($0)) }
                }) else { throw Failure("下载地址不属于 Google 官方 Android SDK 仓库。") }
    }

    static func acceptsRedirect(_ url: URL) -> Bool {
        guard let parts = URLComponents(url: url, resolvingAgainstBaseURL: true),
              parts.scheme?.lowercased() == "https", parts.port == nil || parts.port == 443,
              parts.user == nil, parts.password == nil, parts.fragment == nil,
              let host = parts.host?.lowercased(), !host.hasPrefix("."), !host.contains("..") else { return false }
        return [".gvt1.com", ".google.com", ".googleusercontent.com"].contains { host.hasSuffix($0) }
    }

    func metadata(_ url: URL) throws -> Data {
        try validate(url, suffix: ".xml")
        let response = SDKResponse()
        try receive(url, response)
        return response.data
    }

    func download(_ url: URL, to file: URL, size: Int64, progress: @escaping (Int64) -> Void) throws {
        try validate(url, suffix: ".zip")
        guard size > 0, file.isFileURL, file.host == nil || file.host == "localhost" else {
            throw Failure("下载文件地址或大小无效。")
        }
        // Never truncate a symlink, a shared file or a second installer's partial download.
        let fd = open(file.path, O_RDWR | O_CREAT | O_NOFOLLOW | O_CLOEXEC | O_NONBLOCK, 0o600)
        guard fd >= 0 else { throw Failure("无法创建下载文件，请检查缓存目录权限和磁盘空间。") }
        let handle = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
        defer { try? handle.close() }
        var info = stat()
        guard fstat(fd, &info) == 0, info.st_mode & S_IFMT == S_IFREG, info.st_nlink == 1,
              flock(fd, LOCK_EX | LOCK_NB) == 0 else { throw Failure("下载文件不安全或正被其他进程使用。") }
        let offset = info.st_size > size ? 0 : info.st_size
        progress(offset)
        try checkCancellation()
        // The caller verifies the complete archive's digest, including cache hits.
        if offset == size { return }
        let response = SDKResponse(file: handle, size: size, offset: offset, progress: progress)
        try receive(url, response)
        do { try handle.synchronize() }
        catch { throw Failure("保存下载文件失败，请检查磁盘空间。") }
        try checkCancellation()
    }

    private func receive(_ url: URL, _ response: SDKResponse) throws {
        let config = URLSessionConfiguration.ephemeral
        #if SDK_TRANSFER_TESTS
        config.protocolClasses = [RepositoryStub.self]
        #endif
        config.urlCache = nil
        config.urlCredentialStorage = nil
        config.httpCookieStorage = nil
        config.timeoutIntervalForRequest = 45
        config.timeoutIntervalForResource = response.file == nil ? 90 : 6 * 3600
        // The default private serial delegate queue owns all of SDKResponse's mutable state.
        let session = URLSession(configuration: config, delegate: response, delegateQueue: nil)
        defer { session.invalidateAndCancel() }
        let task = session.dataTask(with: response.request(url))
        lock.lock()
        guard !cancelled, current == nil else {
            lock.unlock()
            try checkCancellation()
            throw Failure("已有下载任务正在运行。")
        }
        current = task
        task.resume()
        lock.unlock()
        response.finished.wait()
        lock.lock()
        current = nil
        lock.unlock()
        try checkCancellation()
        if let failure = response.failure { throw failure }
    }
}

private final class SDKResponse: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    private static let xmlLimit: Int64 = 16 * 1024 * 1024
    let finished = DispatchSemaphore(value: 0)
    let file: FileHandle?
    private let size: Int64?
    private let progress: (Int64) -> Void
    private var offset: Int64
    private var expected: Int64?
    private var accepted = false
    private var redirects = 0
    private(set) var data = Data()
    private(set) var failure: Failure?

    init(file: FileHandle? = nil, size: Int64? = nil, offset: Int64 = 0, progress: @escaping (Int64) -> Void = { _ in }) {
        self.file = file
        self.size = size
        self.offset = offset
        self.progress = progress
    }

    func request(_ url: URL) -> URLRequest {
        var request = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 45)
        request.setValue("identity", forHTTPHeaderField: "Accept-Encoding")
        if offset > 0 { request.setValue("bytes=\(offset)-", forHTTPHeaderField: "Range") }
        return request
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest next: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void) {
        redirects += 1
        guard redirects <= 8, let url = next.url, SDKTransfer.acceptsRedirect(url) else {
            failure = Failure("Google 下载地址重定向异常，已停止下载。")
            task.cancel()
            completionHandler(nil)
            return
        }
        completionHandler(request(url))
    }

    private func validate(_ response: HTTPURLResponse) throws {
        guard let url = response.url, SDKTransfer.acceptsRedirect(url),
              (response.value(forHTTPHeaderField: "Content-Encoding") ?? "identity").lowercased() == "identity"
        else { throw Failure("下载来源或传输编码异常。") }
        let range = response.value(forHTTPHeaderField: "Content-Range")
        let start: Int64
        switch response.statusCode {
        case 200:
            guard range == nil else { throw Failure("下载响应的文件范围异常。") }
            start = 0
        case 206:
            guard let size = size, offset > 0, range?.lowercased() == "bytes \(offset)-\(size - 1)/\(size)"
            else { throw Failure("续传范围与本地文件不匹配，已保留原文件。") }
            start = offset
        default:
            throw Failure("Google 仓库返回 HTTP \(response.statusCode)，请检查网络后重试。")
        }
        expected = size
        if let value = response.value(forHTTPHeaderField: "Content-Length") {
            guard let length = Int64(value), length > 0, length == (size.map { $0 - start } ?? length),
                  size != nil || length <= Self.xmlLimit else { throw Failure("下载响应的文件大小异常。") }
            expected = size ?? length
        }
        offset = start
        accepted = true
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive response: URLResponse,
                    completionHandler: @escaping @Sendable (URLSession.ResponseDisposition) -> Void) {
        guard failure == nil, !accepted, let http = response as? HTTPURLResponse else {
            failure = failure ?? Failure("Google 仓库响应无效。")
            completionHandler(.cancel)
            return
        }
        do {
            try validate(http)
            completionHandler(.allow)
        } catch {
            failure = Failure(error.localizedDescription)
            completionHandler(.cancel)
        }
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive chunk: Data) {
        guard failure == nil, !chunk.isEmpty, dataTask.state != .canceling else { return }
        guard accepted, Int64(chunk.count) <= (expected ?? Self.xmlLimit) - offset else {
            failure = Failure("收到的数据超出文件大小，已停止下载。")
            dataTask.cancel()
            return
        }
        if let file = file {
            do {
                // If Range was ignored, don't discard old bytes until a valid body arrives.
                if offset == 0 { try file.truncate(atOffset: 0) }
                try file.seek(toOffset: UInt64(offset))
                try file.write(contentsOf: chunk)
            } catch {
                failure = Failure("无法写入下载文件，请检查磁盘空间后重试。")
                dataTask.cancel()
                return
            }
        } else {
            data.append(chunk)
        }
        offset += Int64(chunk.count)
        progress(offset)
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        defer { finished.signal() }
        guard failure == nil else { return }
        if let error = error {
            let timedOut = (error as? URLError)?.code == .timedOut
            failure = Failure(timedOut ? "连接 Google 仓库超时，请检查网络后重试。" : "下载中断，请检查网络后重试。")
        } else if !accepted || offset == 0 || (expected != nil && expected != offset) {
            failure = Failure("收到的文件不完整，请重新下载。")
        }
    }
}
