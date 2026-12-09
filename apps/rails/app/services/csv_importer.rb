require "csv"

class CsvImporter
  Row = Struct.new(:sku, :quantity, keyword_init: true)

  def self.call(text)
    CSV.parse(text, headers: true).map { |r| Row.new(sku: r["sku"], quantity: Integer(r["quantity"])) }
  end
end
