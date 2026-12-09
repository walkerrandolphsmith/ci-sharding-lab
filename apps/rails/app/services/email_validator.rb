class EmailValidator
  PATTERN = /\A[^@\s]+@[^@\s]+\.[a-z]{2,}\z/i

  def self.valid?(email)
    PATTERN.match?(email.to_s)
  end
end
