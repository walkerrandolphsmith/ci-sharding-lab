class ShippingQuote
  def self.cents(weight_grams:, express: false)
    base = 500 + (weight_grams / 100.0).ceil * 25
    express ? base * 2 : base
  end
end
