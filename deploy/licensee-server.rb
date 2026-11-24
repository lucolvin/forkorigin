require "json"
require "tmpdir"
require "licensee"
require "webrick"

def detect_with_fsproject(text)
  return nil if text.nil? || text.strip.empty?

  Dir.mktmpdir do |dir|
    File.write(File.join(dir, "LICENSE"), text)
    project = Licensee::Projects::FSProject.new(dir)
    license = project.license
    return nil unless license

    confidence = 100.0
    if project.matched_files.any?
      file = project.matched_files.first
      confidence = file.confidence.to_f if file.respond_to?(:confidence) && file.confidence
    end

    {
      score: confidence,
      license: {
        spdx_id: license.spdx_id,
        name: license.name,
        key: license.key
      }
    }
  end
end

def known_license?(result)
  result && result[:license][:spdx_id] != "NOASSERTION"
end

def better_match?(candidate, current)
  return true if current.nil?
  return false if candidate.nil?

  candidate_known = known_license?(candidate)
  current_known = known_license?(current)
  return true if candidate_known && !current_known
  return false if current_known && !candidate_known

  candidate[:score] > current[:score]
end

def candidate_texts(text)
  candidates = []

  text.scan(/"""\s*(.+?)\s*"""/m).each do |match|
    candidates << match[0]
  end

  if (idx = text =~ /^Copyright/im)
    candidates << text[idx..]
  end

  if (idx = text =~ /^Permission is hereby granted/im)
    candidates << text[idx..]
  end

  if (idx = text =~ /^MIT License/im)
    candidates << text[idx..]
  end

  if (idx = text =~ /^Apache License/im)
    candidates << text[idx..]
  end

  if (idx = text =~ /^BSD /im)
    candidates << text[idx..]
  end

  candidates << text

  candidates.map(&:strip).reject(&:empty?).uniq
end

def detect_license(text)
  best = nil
  candidate_texts(text).each do |candidate|
    result = detect_with_fsproject(candidate)
    best = result if better_match?(result, best)
  end
  best
end

server = WEBrick::HTTPServer.new(Port: 3000, BindAddress: "0.0.0.0")

server.mount_proc "/health" do |_req, res|
  res.status = 200
  res["Content-Type"] = "application/json"
  res.body = { status: "ok" }.to_json
end

server.mount_proc "/detect" do |req, res|
  text = req.body || ""
  res["Content-Type"] = "application/json"
  match = detect_license(text)

  if match
    res.body = { matches: [match] }.to_json
  else
    res.body = { matches: [] }.to_json
  end
end

trap("INT") { server.shutdown }
trap("TERM") { server.shutdown }
server.start
