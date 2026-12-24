import Foundation

// Every URL is intercepted locally, including redirects. The production build has no stub.
final class RepositoryStub: URLProtocol, @unchecked Sendable {
    static var serve: (RepositoryStub) -> Void = { _ in fatalError("Unexpected request") }
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() { Self.serve(self) }
    override func stopLoading() {}

    var range: String? { request.value(forHTTPHeaderField: "Range") }
    func headers(_ status: Int, _ fields: [String:String] = [:], url: URL? = nil) {
        let response = HTTPURLResponse(url: url ?? request.url!, statusCode: status, httpVersion: "HTTP/1.1", headerFields: fields)!
        client!.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
    }
    func write(_ text: String) { client!.urlProtocol(self, didLoad: Data(text.utf8)) }
    func finish() { client!.urlProtocolDidFinishLoading(self) }
    func redirect(_ destination: URL) {
        let response = HTTPURLResponse(url: request.url!, statusCode: 302, httpVersion: "HTTP/1.1", headerFields: ["Location": destination.absoluteString])!
        client!.urlProtocol(self, wasRedirectedTo: URLRequest(url: destination), redirectResponse: response)
    }
}

func rejects(_ description: String, _ body: () throws -> Void) {
    do { try body(); fatalError("Expected rejection for " + description) }
    catch let e as Failure { precondition(!e.localizedDescription.isEmpty) }
    catch { fatalError("Unexpected error for " + description) }
    print("PASS", description)
}

func run() throws {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent("transfer-"+UUID().uuidString)
    try FileManager.default.createDirectory(at: root, withIntermediateDirectories: false)
    defer { try? FileManager.default.removeItem(at: root) }
    let file = root.appendingPathComponent("partial")
    let base = "https://dl.google.com/android/repository/"
    let archive = URL(string: base + "sys-img/google_apis_playstore/arm64-v8a-36.1_r04.zip")!
    let metadata = URL(string: base + "repository2-3.xml")!
    let transfer = SDKTransfer()
    var totals = [Int64]()
    func get(_ t: SDKTransfer = transfer) throws {
        totals = []
        try t.download(archive, to: file, size: 6) { totals.append($0) }
    }
    func expect(_ text: String) {
        let data = try! Data(contentsOf: file)
        precondition(data == Data(text.utf8), "Wrong partial file")
    }
    func seed(_ text: String) throws { try Data(text.utf8).write(to: file) }
    for path in ["http://dl.google.com/android/repository/a.xml", "https://dl.google.com.example.org/android/repository/x.xml",
                 "https://www.google.com/android/repository/a.xml", base + "../a.xml", base + "%2e%2e/a.xml",
                 base + "a.zip", base + "a.xml?override", "https://dl.google.com:444/android/repository/a.xml"] {
        do { _ = try transfer.metadata(URL(string: path)!); fatalError("Accepted invalid initial URL") }
        catch is Failure {}
    }
    for host in ["redirector.gvt1.com", "r1.example.gvt1.com", "dl.google.com", "x.googleusercontent.com"] {
        precondition(SDKTransfer.acceptsRedirect(URL(string: "https://\(host)/file?id=123")!))
    }
    for path in ["http://dl.google.com/", "https://notgoogle.com/", "https://r1.gvt1.com.example.org/",
                 "https://user@redirector.gvt1.com/", "https://dl.google.com:9999/"] {
        precondition(!SDKTransfer.acceptsRedirect(URL(string: path)!))
    }
    print("PASS repository and redirect allowlists")
    RepositoryStub.serve = { s in
        precondition(s.range == nil && s.request.url == metadata)
        s.headers(200, ["Content-Length":"6"])
        s.write("<"); s.write("xml/>"); s.finish()
    }
    let xml = try transfer.metadata(metadata)
    precondition(xml == Data("<xml/>".utf8))
    print("PASS metadata")
    RepositoryStub.serve = { s in s.headers(200, ["Content-Length":"16777217"]); s.finish() }
    rejects("oversized metadata") { _ = try transfer.metadata(metadata) }
    RepositoryStub.serve = { s in s.headers(200); s.finish() }
    rejects("empty metadata") { _ = try transfer.metadata(metadata) }
    RepositoryStub.serve = { s in s.headers(200, ["Content-Length":"7"]); s.write("<xml/>"); s.finish() }
    rejects("incomplete metadata") { _ = try transfer.metadata(metadata) }

    RepositoryStub.serve = { s in
        precondition(s.range == nil)
        s.headers(200, ["Content-Length":"6"])
        s.write("abc")
        s.finish()
    }
    rejects("interruption retains prefix") { try get() }
    expect("abc")
    precondition(totals.first==0 && totals.last==3)

    func resume(_ s: RepositoryStub) {
        precondition(s.range == "bytes=3-")
        s.headers(206, ["Content-Range":"bytes 3-5/6","Content-Length":"3"])
        s.write("def"); s.finish()
    }
    RepositoryStub.serve = resume
    try get()
    expect("abcdef")
    precondition(totals.first==3 && totals.last==6)
    print("PASS validated 206 and cumulative progress")
    RepositoryStub.serve = { _ in fatalError("Fetching a complete file") }
    try get()
    precondition(totals == [6])
    print("PASS cache hit")
    try seed("xxx")
    RepositoryStub.serve = { s in
        precondition(s.range == "bytes=3-")
        s.headers(200, ["Content-Length":"6"])
        s.write("abc"); s.write("def"); s.finish()
    }
    try get()
    expect("abcdef")
    print("PASS ignored Range restarts from zero")
    try seed("stale and oversized")
    RepositoryStub.serve = { s in
        precondition(s.range == nil)
        s.headers(200); s.write("abcdef"); s.finish()
    }
    try get()
    expect("abcdef")
    print("PASS oversized cache and chunked response")
    try seed("abc")
    for (status, fields, name) in [
        (206, ["Content-Range":"bytes 2-5/6"], "wrong start"),
        (206, ["Content-Range":"bytes 3-4/6"], "wrong end"),
        (206, ["Content-Range":"bytes 3-5/7"], "wrong total"),
        (206, ["Content-Length":"3"], "missing Content-Range"),
        (206, ["Content-Range":"bytes 3-5/6", "Content-Length":"7"], "wrong partial length"),
        (200, ["Content-Length":"99"], "wrong full length"),
        (200, ["Content-Encoding":"gzip"], "unexpected encoding"),
        (404, [:], "HTTP error")
    ] {
        RepositoryStub.serve = { s in s.headers(status, fields); s.write("bad"); s.finish() }
        rejects(name) { try get() }
        expect("abc")
    }
    RepositoryStub.serve = { s in s.headers(200); s.write("excess!"); s.finish() }
    rejects("excess data") { try get() }
    expect("abc")

    RepositoryStub.serve = { s in
        guard s.request.url == archive else {fatalError("Followed forbidden redirect")}
        s.redirect(URL(string:"https://example.org/download")!)
    }
    rejects("foreign redirect") { try get() }
    expect("abc")
    RepositoryStub.serve = { s in
        if s.request.url == archive {s.redirect(URL(string:"https://redirector.gvt1.com/download?q=1")!)}
        else {resume(s)}
    }
    try get()
    expect("abcdef")
    print("PASS Range across Google redirect")

    try seed("abc")
    let stopped = SDKTransfer()
    RepositoryStub.serve = { _ in DispatchQueue.global().asyncAfter(deadline: .now()+0.05) { stopped.cancel() } }
    rejects("cancel active transfer") {
        try get(stopped)
    }
    expect("abc")
    stopped.cancel()
    rejects("persistent cancellation") { try stopped.checkCancellation() }
    rejects("cancel before request") { try get(stopped) }
    RepositoryStub.serve = resume
    try get()
    expect("abcdef")
    print("PASS resume after cancellation")

    try seed("abc")
    RepositoryStub.serve = { s in
        s.headers(206, ["Content-Range":"bytes 3-5/6","Content-Length":"3"])
        s.client!.urlProtocol(s, didFailWithError: URLError(.networkConnectionLost))
    }
    rejects("network loss") { try get() }
    expect("abc")
    let link = root.appendingPathComponent("link")
    try FileManager.default.createSymbolicLink(at:link,withDestinationURL:file)
    rejects("symlink destination") { try transfer.download(archive, to:link, size:6) { _ in } }
    try FileManager.default.linkItem(at:file,to:root.appendingPathComponent("duplicate"))
    rejects("hard linked destination") { try get() }
    expect("abc")
}

// Bound any test regression involving a pending transfer.
setbuf(stdout, nil)
DispatchQueue.global().asyncAfter(deadline: .now()+20) { print("FAIL timed out waiting for transfer tests"); exit(1) }
do { try run() }
catch { print("FAIL",error.localizedDescription); exit(1) }
