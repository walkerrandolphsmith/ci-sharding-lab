class AddressNormalizer
  ABBREVIATIONS = { "street" => "St", "avenue" => "Ave", "road" => "Rd" }.freeze

  def self.call(line)
    line.strip.split(/\s+/).map { |word| ABBREVIATIONS.fetch(word.downcase, word.capitalize) }.join(" ")
  end
end
