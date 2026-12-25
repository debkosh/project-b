// words.swift <picture>: the lines of text in it, by macOS's own text recognition.
import AppKit
import Vision
guard let image = NSImage(contentsOfFile: CommandLine.arguments[1])?.cgImage(forProposedRect: nil, context: nil, hints: nil) else {
  fputs("no picture at \(CommandLine.arguments[1])\n", stderr)
  exit(1)
}
let ask = VNRecognizeTextRequest()
try VNImageRequestHandler(cgImage: image).perform([ask])
for line in ask.results ?? [] { print(line.topCandidates(1).first?.string ?? "") }
